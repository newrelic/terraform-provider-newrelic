//go:build unit

package lookup

import (
	"context"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	c, err := NewClient(Config{BaseURL: server.URL + "/", APIKey: "NRAK-secret", UserAgent: "test-agent/1.0"})
	if err != nil {
		t.Fatal(err)
	}
	c.sleep = func(context.Context, time.Duration) error { return nil }
	return c
}

type uploadedForm struct {
	table       string
	tableType   string
	description *string
}

func readUpload(t *testing.T, r *http.Request) uploadedForm {
	t.Helper()
	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" {
		t.Fatalf("expected a multipart upload, got %q (%v)", r.Header.Get("Content-Type"), err)
	}
	var form uploadedForm
	reader := multipart.NewReader(r.Body, params["boundary"])
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(part)
		switch part.FormName() {
		case "table":
			form.table = string(data)
			form.tableType = part.Header.Get("Content-Type")
		case "description":
			s := string(data)
			form.description = &s
		default:
			t.Fatalf("unexpected form field %q", part.FormName())
		}
	}
	return form
}

const metadataJSON = `{"accountId":42,"name":"regions","description":"d","guid":"g-1","size":12,"rows":1,"updatedBy":"someone@example.com","updatedAt":"2026-12-15T19:18:49Z"}`

func TestCreateSendsCanonicalCSVAndAuth(t *testing.T) {
	table, err := Parse("\ufeffa,b\r\n\"x,y\",2")
	if err != nil {
		t.Fatal(err)
	}
	desc := "my table"
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/accounts/42/regions" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Api-Key") != "NRAK-secret" || r.Header.Get("User-Agent") != "test-agent/1.0" || r.Header.Get("Accept") != "application/json" {
			t.Errorf("unexpected headers %v", r.Header)
		}
		form := readUpload(t, r)
		if form.table != "a,b\n\"x,y\",2\n" || form.tableType != "text/csv" {
			t.Errorf("table part = %q (%s); the canonical CSV should be uploaded", form.table, form.tableType)
		}
		if form.description == nil || *form.description != "my table" {
			t.Errorf("description part = %v", form.description)
		}
		_, _ = io.WriteString(w, metadataJSON)
	})
	meta, err := c.Create(context.Background(), 42, "regions", table, &desc)
	if err != nil {
		t.Fatal(err)
	}
	if meta.GUID != "g-1" || meta.Rows != 1 || meta.AccountID != 42 || meta.Description == nil || *meta.Description != "d" {
		t.Fatalf("unexpected metadata %+v", meta)
	}
	if want := time.Date(2026, 12, 15, 19, 18, 49, 0, time.UTC); !meta.UpdatedAt.Equal(want) {
		t.Fatalf("UpdatedAt = %v, want %v", meta.UpdatedAt, want)
	}
}

func TestReplaceDescriptionHandling(t *testing.T) {
	table, _ := Parse("a,b\n1,2\n")
	empty := ""
	for _, tt := range []struct {
		name string
		desc *string
		want *string
	}{
		{"omitted when nil", nil, nil},
		{"sent when empty", &empty, &empty},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPut {
					t.Errorf("method = %s", r.Method)
				}
				got := readUpload(t, r).description
				if (got == nil) != (tt.want == nil) || (got != nil && *got != *tt.want) {
					t.Errorf("description part = %v, want %v", got, tt.want)
				}
				_, _ = io.WriteString(w, metadataJSON)
			})
			if _, err := c.Replace(context.Background(), 42, "regions", table, tt.desc); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestGetMetadataDistinguishesNullFromEmptyDescription(t *testing.T) {
	for _, tt := range []struct {
		body string
		want *string
	}{
		{`{"name":"t","description":null}`, nil},
		{`{"name":"t"}`, nil},
		{`{"name":"t","description":""}`, func() *string { s := ""; return &s }()},
	} {
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, tt.body) })
		meta, err := c.GetMetadata(context.Background(), 1, "t")
		if err != nil {
			t.Fatal(err)
		}
		if (meta.Description == nil) != (tt.want == nil) || (meta.Description != nil && *meta.Description != *tt.want) {
			t.Errorf("%s: description = %v, want %v", tt.body, meta.Description, tt.want)
		}
	}
}

func TestGetCSVReturnsBodyUntouched(t *testing.T) {
	const body = "id,label\n007,\"a,b\"\n"
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "text/csv" || r.Method != http.MethodGet {
			t.Errorf("unexpected request %s accept=%q", r.Method, r.Header.Get("Accept"))
		}
		w.Header().Set("Content-Type", "text/csv")
		_, _ = io.WriteString(w, body)
	})
	got, err := c.GetCSV(context.Background(), 1, "t")
	if err != nil || got != body {
		t.Fatalf("GetCSV = %q, %v", got, err)
	}
}

func TestDeleteAndNotFound(t *testing.T) {
	var deleted atomic.Bool
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete && r.URL.Path == "/v1/accounts/7/gone" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"code":404,"message":"HTTP 404 Not Found"}`)
			return
		}
		deleted.Store(true)
		_, _ = io.WriteString(w, metadataJSON)
	})
	if err := c.Delete(context.Background(), 7, "here"); err != nil || !deleted.Load() {
		t.Fatalf("Delete = %v (deleted=%v)", err, deleted.Load())
	}
	err := c.Delete(context.Background(), 7, "gone")
	if !IsNotFound(err) {
		t.Fatalf("expected a not found error, got %v", err)
	}
	if IsNotFound(nil) || IsAlreadyExists(err) {
		t.Fatal("classifiers should not match unrelated errors")
	}
}

func TestErrorMessages(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		body       string
		wantMsg    string
		wantExists bool
	}{
		{"validation shape", 400, `{"code":400,"message":"Lookup tables must contain at least 2 columns."}`, "Lookup tables must contain at least 2 columns.", false},
		{"already exists", 400, `{"code":400,"message":"Table already exists."}`, "Table already exists.", true},
		{"auth shape", 401, `{"errors":[{"message":"authentication required"}]}`, "authentication required", false},
		{"auth shape with several messages", 403, `{"errors":[{"message":"not authorized for account"},{"message":"second"}]}`, "not authorized for account; second", false},
		{"plain text", 502, `upstream unavailable`, "upstream unavailable", false},
		{"empty body", 500, ``, "Internal Server Error", false},
		{"too large", 413, `{"code":413,"message":"Table size exceeds maximum allowed."}`, "Table size exceeds maximum allowed.", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			})
			// Create is not retried on gateway errors, so one request is made.
			table, _ := Parse("a,b\n1,2\n")
			_, err := c.Create(context.Background(), 1, "t", table, nil)
			apiErr, ok := err.(*APIError)
			if !ok {
				t.Fatalf("expected *APIError, got %T (%v)", err, err)
			}
			if apiErr.StatusCode != tt.status || apiErr.Message != tt.wantMsg {
				t.Fatalf("got %d %q, want %d %q", apiErr.StatusCode, apiErr.Message, tt.status, tt.wantMsg)
			}
			if IsAlreadyExists(err) != tt.wantExists {
				t.Fatalf("IsAlreadyExists = %v", IsAlreadyExists(err))
			}
			if strings.Contains(err.Error(), "NRAK-secret") {
				t.Fatal("the API key must never appear in an error")
			}
		})
	}
}

func TestRetries(t *testing.T) {
	table, _ := Parse("a,b\n1,2\n")
	run := func(t *testing.T, status int, okAfter int32, call func(c *Client) error) (int32, error) {
		var calls atomic.Int32
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if calls.Add(1) > okAfter {
				_, _ = io.WriteString(w, metadataJSON)
				return
			}
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(status)
		})
		err := call(c)
		return calls.Load(), err
	}
	create := func(c *Client) error { _, err := c.Create(context.Background(), 1, "t", table, nil); return err }
	replace := func(c *Client) error { _, err := c.Replace(context.Background(), 1, "t", table, nil); return err }
	read := func(c *Client) error { _, err := c.GetMetadata(context.Background(), 1, "t"); return err }

	t.Run("429 is retried for every method", func(t *testing.T) {
		for name, call := range map[string]func(*Client) error{"create": create, "replace": replace, "read": read} {
			if calls, err := run(t, 429, 2, call); err != nil || calls != 3 {
				t.Errorf("%s: calls=%d err=%v, want 3 calls and success", name, calls, err)
			}
		}
	})
	t.Run("503 is retried for repeatable methods", func(t *testing.T) {
		for name, call := range map[string]func(*Client) error{"replace": replace, "read": read} {
			if calls, err := run(t, 503, 1, call); err != nil || calls != 2 {
				t.Errorf("%s: calls=%d err=%v, want 2 calls and success", name, calls, err)
			}
		}
	})
	t.Run("503 is not retried for create", func(t *testing.T) {
		if calls, err := run(t, 503, 1, create); err == nil || calls != 1 {
			t.Errorf("calls=%d err=%v, want 1 call and an error", calls, err)
		}
	})
	t.Run("gives up after three attempts", func(t *testing.T) {
		if calls, err := run(t, 503, 99, read); err == nil || calls != 3 {
			t.Errorf("calls=%d err=%v, want 3 calls and an error", calls, err)
		}
	})
	t.Run("client errors are not retried", func(t *testing.T) {
		if calls, err := run(t, 400, 99, read); err == nil || calls != 1 {
			t.Errorf("calls=%d err=%v, want 1 call and an error", calls, err)
		}
	})
	t.Run("a canceled context stops the wait", func(t *testing.T) {
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(429) })
		ctx, cancel := context.WithCancel(context.Background())
		c.sleep = func(ctx context.Context, d time.Duration) error { cancel(); return ctx.Err() }
		if _, err := c.GetMetadata(ctx, 1, "t"); err == nil || !strings.Contains(err.Error(), "canceled") {
			t.Errorf("expected a cancellation error, got %v", err)
		}
	})
}

func TestTablePathEscapesTheName(t *testing.T) {
	var gotPath string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		_, _ = io.WriteString(w, metadataJSON)
	})
	if _, err := c.GetMetadata(context.Background(), 9, "a/b c?d"); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/accounts/9/a%2Fb%20c%3Fd" {
		t.Fatalf("path = %q", gotPath)
	}
}

func TestBaseURLForRegion(t *testing.T) {
	for region, want := range map[string]string{
		"":   "https://nrql-lookup.service.newrelic.com",
		"US": "https://nrql-lookup.service.newrelic.com",
		"us": "https://nrql-lookup.service.newrelic.com",
		"EU": "https://nrql-lookup.service.eu.newrelic.com",
		"JP": "https://nrql-lookup.service.jp.newrelic.com",
	} {
		got, err := BaseURLForRegion(region)
		if err != nil || got != want {
			t.Errorf("BaseURLForRegion(%q) = %q, %v; want %q", region, got, err, want)
		}
	}
	for _, region := range []string{"GOV", "FEDRAMP", "Staging", "nowhere"} {
		if _, err := BaseURLForRegion(region); err == nil || !strings.Contains(err.Error(), region) {
			t.Errorf("BaseURLForRegion(%q) should fail and name the region, got %v", region, err)
		}
	}
}

func TestNewClientValidatesConfig(t *testing.T) {
	if _, err := NewClient(Config{APIKey: "k"}); err == nil {
		t.Error("a missing base URL should be rejected")
	}
	if _, err := NewClient(Config{BaseURL: "https://example.com"}); err == nil {
		t.Error("a missing API key should be rejected")
	}
}

func TestListAcceptsBothShapes(t *testing.T) {
	for name, body := range map[string]string{
		"wrapped": `{"summaries":[{"name":"a","rows":1},{"name":"b","rows":2}]}`,
		"bare":    `[{"name":"a","rows":1},{"name":"b","rows":2}]`,
	} {
		t.Run(name, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/accounts/5" {
					t.Errorf("path = %s", r.URL.Path)
				}
				_, _ = io.WriteString(w, body)
			})
			tables, err := c.List(context.Background(), 5)
			if err != nil || len(tables) != 2 || tables[0].Name != "a" || tables[1].Rows != 2 {
				t.Fatalf("List = %+v, %v", tables, err)
			}
		})
	}
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, `{"summaries":[]}`) })
	if tables, err := c.List(context.Background(), 5); err != nil || len(tables) != 0 {
		t.Fatalf("an empty account should list nothing, got %+v, %v", tables, err)
	}
}
