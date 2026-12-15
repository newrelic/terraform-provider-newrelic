//go:build lookupdiff

package lookup

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math/rand"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestLiveDifferential uploads randomized, deliberately hostile CSV files to the real lookup
// tables service and checks that this package and the service agree on
//
//  1. whether the file is acceptable, and
//  2. for accepted files, the exact cells the service reads back.
//
// It is a manual verification tool, not part of CI:
//
//	NEW_RELIC_API_KEY=... NEW_RELIC_ACCOUNT_ID=... LOOKUP_DIFF_N=500 \
//	  go test -tags lookupdiff ./internal/lookup -run TestLiveDifferential -v -timeout 30m
func TestLiveDifferential(t *testing.T) {
	apiKey, account := os.Getenv("NEW_RELIC_API_KEY"), os.Getenv("NEW_RELIC_ACCOUNT_ID")
	if apiKey == "" || account == "" {
		t.Skip("NEW_RELIC_API_KEY and NEW_RELIC_ACCOUNT_ID are required")
	}
	accountID, err := strconv.Atoi(account)
	if err != nil {
		t.Fatal(err)
	}
	n := 300
	if v := os.Getenv("LOOKUP_DIFF_N"); v != "" {
		n, _ = strconv.Atoi(v)
	}
	seed := time.Now().UnixNano()
	if v := os.Getenv("LOOKUP_DIFF_SEED"); v != "" {
		seed, _ = strconv.ParseInt(v, 10, 64)
	}
	t.Logf("seed %d, %d cases", seed, n)
	r := rand.New(rand.NewSource(seed))

	client, err := NewClient(Config{BaseURL: baseURLUS, APIKey: apiKey})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	name := fmt.Sprintf("tfdiff_%d", time.Now().Unix())
	httpc := &http.Client{Timeout: time.Minute}
	upload := func(method, raw string) (int, string) {
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", `form-data; name="table"; filename="t.csv"`)
		h.Set("Content-Type", "text/csv")
		part, _ := w.CreatePart(h)
		_, _ = io.WriteString(part, raw)
		_ = w.Close()
		req, _ := http.NewRequest(method, fmt.Sprintf("%s/v1/accounts/%d/%s", baseURLUS, accountID, name), &body)
		req.Header.Set("Api-Key", apiKey)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Content-Type", w.FormDataContentType())
		resp, err := httpc.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	// Seed the table so every case can be a PUT.
	if code, body := upload(http.MethodPost, "a,b\n1,2\n"); code != 200 {
		t.Fatalf("could not create the scratch table: %d %s", code, body)
	}
	t.Cleanup(func() { _ = client.Delete(ctx, accountID, name) })

	var onlyMine, onlyServer, contentDiffs, bothAccept, bothReject, strictByDesign int
	for i := 0; i < n; i++ {
		raw := randomRawCSV(r)
		mine, myErr := Parse(raw)
		code, body := upload(http.MethodPut, raw)
		serverOK := code == 200

		// Some inputs the service accepts are rejected here on purpose, because the service cannot
		// give them back unambiguously. They are counted, not reported.
		deliberate := myErr != nil && (strings.ContainsRune(raw, 0) || strings.Contains(myErr.Error(), "byte-order mark"))

		switch {
		case myErr == nil && serverOK:
			bothAccept++
		case myErr != nil && !serverOK:
			bothReject++
		case deliberate && serverOK:
			strictByDesign++
		}

		switch {
		case myErr == nil && !serverOK:
			onlyMine++
			t.Errorf("case %d: this package accepts but the service rejects (%d %s)\n  csv %q", i, code, body, raw)
		case myErr != nil && serverOK && !deliberate:
			onlyServer++
			t.Errorf("case %d: the service accepts but this package rejects (%v)\n  csv %q", i, myErr, raw)
		case myErr == nil && serverOK:
			back, err := client.GetCSV(ctx, accountID, name)
			if err != nil {
				t.Fatalf("case %d: reading back: %v", i, err)
			}
			records, err := Records(back)
			if err != nil {
				t.Errorf("case %d: the service's own CSV does not parse: %v\n  read-back %q", i, err, back)
				continue
			}
			want := append([][]string{mine.Header}, mine.Rows...)
			if !reflect.DeepEqual(records, want) {
				contentDiffs++
				t.Errorf("case %d: the service reads back different cells\n  sent      %q\n  mine      %q\n  read-back %q", i, raw, want, records)
			}
			if !Equivalent(raw, back) {
				t.Errorf("case %d: Equivalent says the upload and its read-back differ\n  sent %q\n  back %q", i, raw, back)
			}
			if !Equivalent(raw, mine.CSV()) {
				t.Errorf("case %d: Equivalent says the upload and its canonical form differ\n  sent %q", i, raw)
			}
			// What the provider actually uploads is the canonical form; it must be stored as is.
			if code, body := upload(http.MethodPut, mine.CSV()); code != 200 {
				t.Errorf("case %d: the canonical form is rejected (%d %s)\n  canonical %q", i, code, body, mine.CSV())
			} else if back2, err := client.GetCSV(ctx, accountID, name); err != nil {
				t.Fatalf("case %d: reading back the canonical form: %v", i, err)
			} else if records2, err := Records(back2); err != nil || !reflect.DeepEqual(records2, want) {
				contentDiffs++
				t.Errorf("case %d: uploading the canonical form changes the cells (%v)\n  canonical %q\n  read-back %q", i, err, mine.CSV(), back2)
			}
		}
	}
	t.Logf("done: %d cases; both accept: %d; both reject: %d; rejected here on purpose: %d; accepted only by this package: %d; accepted only by the service: %d; read-back content differences: %d", n, bothAccept, bothReject, strictByDesign, onlyMine, onlyServer, contentDiffs)
}

var rawAlphabet = []string{",", "\"", "\n", "\r", "\r\n", " ", "a", "B", "0", "1.0", "\ufeff", "é", "é", "\t", "null", "'", "\"\"", "\x00", "\x01", ";", "\u2028"}

func rawValue(r *rand.Rand) string {
	var b strings.Builder
	for i, n := 0, r.Intn(5); i < n; i++ {
		b.WriteString(rawAlphabet[r.Intn(len(rawAlphabet))])
	}
	return b.String()
}

// randomRawCSV builds a table of hostile values and writes it the way a person or a tool might:
// mostly well-formed, sometimes quoted throughout or sloppily, now and then damaged by one edit.
func randomRawCSV(r *rand.Rand) string {
	cols := MinColumns + r.Intn(3)
	rows := 1 + r.Intn(4)
	terminators := []string{"\n", "\r\n", "\r"}
	term := terminators[r.Intn(len(terminators))]

	var b strings.Builder
	if r.Intn(8) == 0 {
		b.WriteString("\ufeff")
	}
	writeField := func(v string, header bool) {
		if header && strings.TrimSpace(v) == "" {
			v = "h" + v
		}
		quoted := `"` + strings.ReplaceAll(v, `"`, `""`) + `"`
		switch mode := r.Intn(10); {
		case mode < 6: // quote only what needs it
			if strings.ContainsAny(v, ",\"\r\n") {
				b.WriteString(quoted)
			} else {
				b.WriteString(v)
			}
		case mode < 8: // quote everything
			b.WriteString(quoted)
		default: // sloppy: write as is, even when that is not well-formed
			b.WriteString(v)
		}
	}
	for row := 0; row <= rows; row++ {
		for c := 0; c < cols; c++ {
			if c > 0 {
				b.WriteByte(',')
			}
			writeField(rawValue(r), row == 0)
		}
		if row < rows || r.Intn(3) > 0 {
			b.WriteString(term)
		}
	}
	out := []rune(b.String())
	if r.Intn(10) == 0 && len(out) > 0 { // damage: delete or insert one character
		i := r.Intn(len(out))
		if r.Intn(2) == 0 {
			out = append(out[:i], out[i+1:]...)
		} else {
			ins := []rune(rawAlphabet[r.Intn(len(rawAlphabet))])
			out = append(out[:i], append(ins, out[i:]...)...)
		}
	}
	return string(out)
}
