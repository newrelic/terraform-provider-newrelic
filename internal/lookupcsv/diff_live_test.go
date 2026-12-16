//go:build lookupdiff

package lookupcsv

import (
	"errors"
	"fmt"
	"math/rand"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/newrelic/newrelic-client-go/v2/pkg/config"
	"github.com/newrelic/newrelic-client-go/v2/pkg/lookuptables"
	"github.com/newrelic/newrelic-client-go/v2/pkg/region"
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
//	  go test -tags lookupdiff ./internal/lookupcsv -run TestLiveDifferential -v -timeout 30m
//
// NEW_RELIC_REGION selects the region of the service, US by default.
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

	cfg := config.New()
	cfg.PersonalAPIKey = apiKey
	cfg.LogLevel = "error"
	if r := os.Getenv("NEW_RELIC_REGION"); r != "" {
		name, err := region.Parse(r)
		if err != nil {
			t.Fatal(err)
		}
		reg, err := region.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := cfg.SetRegion(reg); err != nil {
			t.Fatal(err)
		}
	}
	client := lookuptables.New(cfg)
	name := fmt.Sprintf("tfdiff_%d", time.Now().Unix())
	// upload stores raw as the table and returns the status of the response and its message.
	create := true
	upload := func(raw string) (int, string) {
		input := lookuptables.LookupTableInput{CSV: raw}
		var err error
		if create {
			_, err = client.CreateLookupTable(accountID, name, input)
		} else {
			_, err = client.UpdateLookupTable(accountID, name, input)
		}
		if err == nil {
			return 200, ""
		}
		var apiErr *lookuptables.APIError
		if !errors.As(err, &apiErr) {
			t.Fatal(err)
		}
		return apiErr.StatusCode, apiErr.Message
	}
	// Seed the table so every case can be a PUT.
	if code, body := upload("a,b\n1,2\n"); code != 200 {
		t.Fatalf("could not create the scratch table: %d %s", code, body)
	}
	create = false
	t.Cleanup(func() { _, _ = client.DeleteLookupTable(accountID, name) })

	var onlyMine, onlyServer, contentDiffs, bothAccept, bothReject, strictByDesign int
	for i := 0; i < n; i++ {
		raw := randomRawCSV(r)
		mine, myErr := Parse(raw)
		code, body := upload(raw)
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
			back, err := client.GetLookupTableCSV(accountID, name)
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
			if code, body := upload(mine.CSV()); code != 200 {
				t.Errorf("case %d: the canonical form is rejected (%d %s)\n  canonical %q", i, code, body, mine.CSV())
			} else if back2, err := client.GetLookupTableCSV(accountID, name); err != nil {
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
