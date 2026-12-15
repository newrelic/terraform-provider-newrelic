package lookup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Regional endpoints of the lookup tables service. Gov, FedRAMP and Staging have no public
// endpoint; use Config.BaseURL to point at one.
const (
	baseURLUS = "https://nrql-lookup.service.newrelic.com"
	baseURLEU = "https://nrql-lookup.service.eu.newrelic.com"
	baseURLJP = "https://nrql-lookup.service.jp.newrelic.com"
)

const (
	maxResponseBytes = 16 << 20
	maxAttempts      = 3
)

// BaseURLForRegion returns the endpoint of the lookup tables service for a New Relic region.
func BaseURLForRegion(region string) (string, error) {
	switch strings.ToUpper(region) {
	case "", "US":
		return baseURLUS, nil
	case "EU":
		return baseURLEU, nil
	case "JP":
		return baseURLJP, nil
	default:
		return "", fmt.Errorf("lookup tables are not available in the %q region: the lookup tables service has no endpoint for it", region)
	}
}

// Config configures a Client.
type Config struct {
	// BaseURL is the service endpoint, without a trailing slash.
	BaseURL string
	// APIKey is a New Relic user API key.
	APIKey string
	// UserAgent identifies the caller. Optional.
	UserAgent string
	// HTTPClient carries the requests. Optional; the default has a two minute timeout.
	HTTPClient *http.Client
}

// Client talks to the lookup tables service.
type Client struct {
	baseURL   string
	apiKey    string
	userAgent string
	http      *http.Client
	// sleep is replaced in tests so retries do not wait.
	sleep func(context.Context, time.Duration) error
}

// NewClient returns a Client for the given configuration.
func NewClient(cfg Config) (*Client, error) {
	if cfg.BaseURL == "" {
		return nil, errors.New("the lookup tables client needs a base URL")
	}
	if cfg.APIKey == "" {
		return nil, errors.New("the lookup tables client needs a user API key")
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 2 * time.Minute}
	}
	return &Client{
		baseURL:   strings.TrimRight(cfg.BaseURL, "/"),
		apiKey:    cfg.APIKey,
		userAgent: cfg.UserAgent,
		http:      httpClient,
		sleep:     sleepContext,
	}, nil
}

// Metadata describes a stored table. The email address of whoever last changed it, which the
// service also reports, is omitted.
type Metadata struct {
	AccountID   int       `json:"accountId"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	GUID        string    `json:"guid"`
	Size        int       `json:"size"`
	Rows        int       `json:"rows"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// APIError is an error response from the service.
type APIError struct {
	Method     string
	Path       string
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("lookup tables API: %s %s returned %d: %s", e.Method, e.Path, e.StatusCode, e.Message)
}

// IsNotFound reports whether err says the table (or the account) does not exist.
func IsNotFound(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

// IsAlreadyExists reports whether err says a table with that name already exists.
func IsAlreadyExists(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusBadRequest &&
		strings.Contains(strings.ToLower(apiErr.Message), "already exists")
}

// Create stores a new table. It fails when a table with that name already exists.
func (c *Client) Create(ctx context.Context, accountID int, name string, table *Table, description *string) (*Metadata, error) {
	return c.upload(ctx, http.MethodPost, accountID, name, table, description)
}

// Replace overwrites a table. The table is replaced as a whole: a nil description clears the
// stored one, and the table's guid changes.
func (c *Client) Replace(ctx context.Context, accountID int, name string, table *Table, description *string) (*Metadata, error) {
	return c.upload(ctx, http.MethodPut, accountID, name, table, description)
}

func (c *Client) upload(ctx context.Context, method string, accountID int, name string, table *Table, description *string) (*Metadata, error) {
	csv := table.CSV()
	build := func() (io.Reader, string, error) {
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		header := make(textproto.MIMEHeader)
		header.Set("Content-Disposition", `form-data; name="table"; filename="table.csv"`)
		header.Set("Content-Type", "text/csv")
		part, err := w.CreatePart(header)
		if err != nil {
			return nil, "", err
		}
		if _, err := io.WriteString(part, csv); err != nil {
			return nil, "", err
		}
		if description != nil {
			if err := w.WriteField("description", *description); err != nil {
				return nil, "", err
			}
		}
		if err := w.Close(); err != nil {
			return nil, "", err
		}
		return &body, w.FormDataContentType(), nil
	}

	var meta Metadata
	if err := c.do(ctx, method, c.tablePath(accountID, name), "application/json", build, &meta); err != nil {
		return nil, err
	}
	return &meta, nil
}

// GetMetadata returns the description and bookkeeping details of a table.
func (c *Client) GetMetadata(ctx context.Context, accountID int, name string) (*Metadata, error) {
	var meta Metadata
	if err := c.do(ctx, http.MethodGet, c.tablePath(accountID, name), "application/json", nil, &meta); err != nil {
		return nil, err
	}
	return &meta, nil
}

// GetCSV returns the content of a table as the service writes it. Cell text is returned as
// uploaded; only the formatting is normalized.
func (c *Client) GetCSV(ctx context.Context, accountID int, name string) (string, error) {
	var csv rawBody
	if err := c.do(ctx, http.MethodGet, c.tablePath(accountID, name), "text/csv", nil, &csv); err != nil {
		return "", err
	}
	return string(csv), nil
}

// List returns the details of every table of an account, without their content.
func (c *Client) List(ctx context.Context, accountID int) ([]Metadata, error) {
	var payload rawBody
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/v1/accounts/%d", accountID), "application/json", nil, &payload); err != nil {
		return nil, err
	}
	// The service wraps the list in {"summaries": [...]}; its documentation shows a bare array.
	var wrapped struct {
		Summaries []Metadata `json:"summaries"`
	}
	if err := json.Unmarshal(payload, &wrapped); err == nil {
		return wrapped.Summaries, nil
	}
	var bare []Metadata
	if err := json.Unmarshal(payload, &bare); err != nil {
		return nil, fmt.Errorf("lookup tables API: decoding the list of tables: %w", err)
	}
	return bare, nil
}

// Delete removes a table. It returns an error for which IsNotFound is true if there is none.
func (c *Client) Delete(ctx context.Context, accountID int, name string) error {
	return c.do(ctx, http.MethodDelete, c.tablePath(accountID, name), "application/json", nil, nil)
}

func (c *Client) tablePath(accountID int, name string) string {
	return fmt.Sprintf("/v1/accounts/%d/%s", accountID, url.PathEscape(name))
}

// rawBody is a response target that keeps the body undecoded.
type rawBody []byte

type bodyBuilder func() (io.Reader, string, error)

func (c *Client) do(ctx context.Context, method, path, accept string, build bodyBuilder, out interface{}) error {
	idempotent := method != http.MethodPost
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		retryAfter, err := c.once(ctx, method, path, accept, build, out)
		if err == nil {
			return nil
		}
		lastErr = err
		var apiErr *APIError
		if !errors.As(err, &apiErr) || attempt == maxAttempts || !shouldRetry(apiErr.StatusCode, idempotent) {
			return err
		}
		delay := retryAfter
		if delay <= 0 {
			delay = time.Duration(attempt) * 500 * time.Millisecond
		}
		if err := c.sleep(ctx, delay); err != nil {
			return err
		}
	}
	return lastErr
}

// shouldRetry reports whether a response is worth repeating. A 429 was not processed, so it is
// safe for every method; a gateway error may have been, so only repeatable methods retry it.
func shouldRetry(status int, idempotent bool) bool {
	switch status {
	case http.StatusTooManyRequests:
		return true
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return idempotent
	}
	return false
}

func (c *Client) once(ctx context.Context, method, path, accept string, build bodyBuilder, out interface{}) (time.Duration, error) {
	var body io.Reader
	var contentType string
	if build != nil {
		var err error
		body, contentType, err = build()
		if err != nil {
			return 0, fmt.Errorf("building the %s %s request: %w", method, path, err)
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Api-Key", c.apiKey)
	req.Header.Set("Accept", accept)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("lookup tables API: %s %s: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return 0, fmt.Errorf("lookup tables API: reading the response to %s %s: %w", method, path, err)
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return parseRetryAfter(resp.Header.Get("Retry-After")), &APIError{
			Method:     method,
			Path:       path,
			StatusCode: resp.StatusCode,
			Message:    errorMessage(payload, resp.StatusCode),
		}
	}
	switch target := out.(type) {
	case nil:
	case *rawBody:
		*target = payload
	default:
		if err := json.Unmarshal(payload, target); err != nil {
			return 0, fmt.Errorf("lookup tables API: decoding the response to %s %s: %w", method, path, err)
		}
	}
	return 0, nil
}

// errorMessage extracts the message from either error shape the service uses:
// {"code":400,"message":"..."} for validation errors and {"errors":[{"message":"..."}]} for
// authentication and authorization errors.
func errorMessage(payload []byte, status int) string {
	var shaped struct {
		Message string `json:"message"`
		Errors  []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(payload, &shaped); err == nil {
		if shaped.Message != "" {
			return shaped.Message
		}
		var messages []string
		for _, e := range shaped.Errors {
			if e.Message != "" {
				messages = append(messages, e.Message)
			}
		}
		if len(messages) > 0 {
			return strings.Join(messages, "; ")
		}
	}
	if text := strings.TrimSpace(string(payload)); text != "" && len(text) <= 300 {
		return text
	}
	return http.StatusText(status)
}

func parseRetryAfter(value string) time.Duration {
	seconds, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || seconds <= 0 {
		return 0
	}
	if seconds > 30 {
		seconds = 30
	}
	return time.Duration(seconds) * time.Second
}

func sleepContext(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
