package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ledger-data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui, _ := fs.Sub(webFiles, "web")
	s := NewServer(store, ui)
	s.now = func() time.Time { return time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC) }
	return s, path
}

func call(t *testing.T, s *Server, method, path string, body any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestEntryFlowConfirmAndPersist(t *testing.T) {
	s, path := newTestServer(t)
	steps := []map[string]any{
		{"kind": "party", "name": "Asha Traders", "role": "supplier"},
		{"kind": "fact", "party": 0, "fy": "2026-27", "over": "yes"},
		{"kind": "fact", "party": 1, "fy": "2026-27", "resident": "yes"},
		{"kind": "invoice", "party": 1, "date": "2026-04-10", "amount": "30,00,000"},
		{"kind": "invoice", "party": 1, "date": "2026-05-10", "amount": "25,00,000", "deducted": "500"},
	}
	for _, st := range steps {
		if code, out := call(t, s, "POST", "/api/entries", st); code != 200 {
			t.Fatalf("%v: %d %v", st, code, out)
		}
	}
	// A late invoice dated before the others moves the threshold: refused until confirmed.
	late := map[string]any{"kind": "invoice", "party": 1, "date": "2026-04-05", "amount": "5,00,000"}
	code, out := call(t, s, "POST", "/api/entries", late)
	if code != http.StatusConflict || len(out["changes"].([]any)) != 1 {
		t.Fatalf("want 409 naming one changed entry, got %d %v", code, out)
	}
	late["confirm"] = true
	if code, out = call(t, s, "POST", "/api/entries", late); code != 200 {
		t.Fatalf("confirmed: %d %v", code, out)
	}
	// Reopen from disk: the ledger survives a restart.
	store, err := OpenStore(path)
	if err != nil || len(store.Log().Entries) != 6 {
		t.Fatalf("reopen: %v, %d entries", err, len(store.Log().Entries))
	}
	if code, out = call(t, s, "POST", "/api/entries", map[string]any{"kind": "invoice", "party": 1, "amount": "1,5"}); code != 400 || !strings.Contains(out["error"].(string), "1,5") {
		t.Errorf("a malformed comma must be refused, naming what was typed: %d %v", code, out)
	}
	if code, _ = call(t, s, "POST", "/api/entries", map[string]any{"kind": "invoice", "party": 1, "amount": "1", "bogus": 1}); code != 400 {
		t.Errorf("an unknown field must be refused, got %d", code)
	}
}

func TestDecideEndpoint(t *testing.T) {
	s, _ := newTestServer(t)
	code, out := call(t, s, "POST", "/api/decide", map[string]any{"date": "2026-06-01", "buyerOver": "yes", "sellerResident": "yes", "before": "45,00,000", "amount": "10,00,000", "noPAN": true})
	if code != 200 || out["tax"].(float64) != 25_000_00 || out["taxable"].(float64) != 5_00_000_00 {
		t.Fatalf("Rs 5 L over at 5%% = Rs 25,000: %d %v", code, out)
	}
	code, out = call(t, s, "POST", "/api/decide", map[string]any{"date": "2026-06-01", "buyerOver": "maybe", "amount": "1"})
	if code != 400 {
		t.Errorf("an unknown answer value must be refused, got %d %v", code, out)
	}
}

func TestDamagedFileIsRefused(t *testing.T) {
	dir := t.TempDir()
	// Review: entries that parse as JSON but could never have been recorded must
	// be refused too: they replayed into wrong totals or crashed every page.
	party := `{"seq":1,"kind":"party","name":"A","role":"supplier"}`
	bad := func(entry string) string { return `{"version":1,"entries":[` + party + `,` + entry + `]}` }
	for name, body := range map[string]string{"empty.json": "", "cut.json": `{"version":1,"entries":[{"seq":1`, "gap.json": `{"version":1,"entries":[{"seq":2}]}`,
		"no-date.json":       bad(`{"seq":2,"kind":"invoice","party":1,"paise":100}`),
		"bad-date.json":      bad(`{"seq":2,"kind":"invoice","party":1,"date":"26-4-10","paise":100}`),
		"no-party.json":      bad(`{"seq":2,"kind":"invoice","party":42,"date":"2026-05-01","paise":100}`),
		"unknown-kind.json":  bad(`{"seq":2,"kind":"edit","party":1,"date":"2026-05-01","paise":100}`),
		"negative.json":      bad(`{"seq":2,"kind":"invoice","party":1,"date":"2026-05-01","paise":-100}`),
		"bad-answer.json":    bad(`{"seq":2,"kind":"fact","fy":"2026-27","over":"maybe"}`),
		"over-deducted.json": bad(`{"seq":2,"kind":"invoice","party":1,"date":"2026-05-01","paise":100,"deducted":1000}`),
	} {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte(body), 0o600)
		if _, err := OpenStore(p); err == nil {
			t.Errorf("%s must be refused, not opened as an empty ledger", name)
		}
	}
}

func TestUIServed(t *testing.T) {
	s, _ := newTestServer(t)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Content-Security-Policy") {
		t.Errorf("index not served: %d", rec.Code)
	}
}

// Review: at 390px the year tiles split "Rs 65,00,000.00" across lines (a
// crore figure could break between digits), and the printed ledger lost its
// Rate, Tax due and Deducted columns because the 940px desktop width also
// matched an A4 page. Browser-checked; these lines keep the two rules in place.
func TestAmountsStayWholeAndPrintFits(t *testing.T) {
	raw, err := fs.ReadFile(webFiles, "web/assets/app.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(raw)
	tile := css[strings.Index(css, ".counts .c .n {"):]
	tile = tile[:strings.Index(tile, "}")]
	if !strings.Contains(tile, "white-space: nowrap") || strings.Contains(tile, "anywhere") {
		t.Errorf("tile amounts must not break: %s", tile)
	}
	if strings.Contains(css, "@media (min-width: 701px)") || !strings.Contains(css, "@media screen and (min-width: 701px)") {
		t.Error("the 940px ledger width must apply on screen only, never to a printed page")
	}
}
