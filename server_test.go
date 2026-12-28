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

	"github.com/sreenivas-sadhu-prabhakara/agri-e-way-bill-exemption-checker/internal/agriewb"
)

func testServer(t *testing.T) (*Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui, _ := fs.Sub(webFiles, "web")
	clock := func() time.Time { return time.Date(2026, 12, 10, 12, 0, 0, 0, agriewb.IST) }
	return NewServer(store, ui, clock), path
}

func call(t *testing.T, s http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if raw, ok := body.(string); ok {
			buf.WriteString(raw)
		} else {
			_ = json.NewEncoder(&buf).Encode(body)
		}
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(method, path, &buf))
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

var packed = agriewb.Movement{Date: "2026-12-10", FromState: 29, ToState: 33, Mode: "road", Purpose: "supply",
	Lines: []agriewb.Line{{Goods: "Rice 10 kg packs", EntryKey: "10/2025:67", Matches: "yes", Prepacked: "yes", PackQty: "10", PackUnit: "kg",
		TaxableRs: "80000", RatePct: "5", Qty: "1200", Unit: "KGS"}}}

func TestServerFlow(t *testing.T) {
	s, path := testServer(t)
	code, st := call(t, s, "GET", "/api/state", nil)
	if code != 200 || st["today"] != "2026-12-10" || len(st["entries"].([]any)) < 100 {
		t.Fatalf("state: %d %v", code, st["today"])
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("looking must not create the data file")
	}
	code, v := call(t, s, "POST", "/api/decide", packed)
	if code != 200 || v["outcome"] != "needed" {
		t.Fatalf("decide: %d %v", code, v)
	}
	// The page cannot slip a verdict in: unknown fields are refused.
	if code, _ := call(t, s, "POST", "/api/checks", `{"ref":"x","movement":{},"verdict":{"outcome":"not_needed"}}`); code != 400 {
		t.Fatalf("a client verdict must be refused, got %d", code)
	}
	code, c := call(t, s, "POST", "/api/checks", map[string]any{"ref": "Trip 7", "movement": packed})
	if code != 200 || c["id"].(float64) != 1 {
		t.Fatalf("save: %d %v", code, c)
	}
	pa := agriewb.PartA{SupplyType: "O", SubSupplyType: 1, DocType: "INV", DocNo: "INV-1", DocDate: "2026-12-10",
		From: agriewb.Party{GSTIN: "29AABCU9603R1ZJ", Name: "A", Place: "Mandya", PIN: "571401"},
		To:   agriewb.Party{GSTIN: "33AAACR5055K1ZE", Name: "B", Place: "Hosur", PIN: "635109"}, DistanceKm: 160}
	bad := pa
	bad.DocDate = "2026-12-11"
	code, r := call(t, s, "POST", "/api/checks/1/prepare", bad)
	if code != 200 || r["request"] != nil {
		t.Fatalf("a future document must not prepare: %v", r)
	}
	code, r = call(t, s, "POST", "/api/checks/1/prepare", pa)
	if code != 200 || r["request"] == nil {
		t.Fatalf("prepare: %d %v", code, r)
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest("GET", "/api/checks/1/request.json", nil))
	disp := rec.Header().Get("Content-Disposition")
	if rec.Code != 200 || !strings.Contains(disp, "ewb-request-check-1.json") || strings.Contains(disp, "29AABCU") {
		t.Fatalf("download: %d %q", rec.Code, disp)
	}
	if !strings.Contains(rec.Body.String(), `"totInvValue": 84000.00`) {
		t.Fatalf("body: %s", rec.Body.String())
	}
	if code, _ := call(t, s, "POST", "/api/checks/1/ewb", map[string]string{"ewbNo": "12345"}); code != 422 {
		t.Fatalf("a short number must be refused: %d", code)
	}
	if code, _ := call(t, s, "POST", "/api/checks/1/ewb", map[string]string{"ewbNo": "12345678901234"}); code != 200 {
		t.Fatal("a 14-digit number must be accepted")
	}
	if code, _ := call(t, s, "POST", "/api/checks/9/prepare", pa); code != 422 {
		t.Fatal("an unknown check must be refused")
	}

	// Restart: everything is still there.
	store2, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	store2.Read(func(d *agriewb.Data) {
		if len(d.Checks) != 1 || len(d.Checks[0].Events) != 2 || d.Checks[0].Events[1].EWBNo != "12345678901234" {
			t.Fatalf("after restart: %+v", d.Checks)
		}
	})
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("data file mode %v", info.Mode().Perm())
	}
}

func TestEntryCorrectionDryRun(t *testing.T) {
	s, _ := testServer(t)
	call(t, s, "POST", "/api/entry/confirm", map[string]any{"key": "10/2025:67", "version": 1, "note": "Gazette"})
	loose := packed
	loose.Lines = []agriewb.Line{{EntryKey: "10/2025:67", Matches: "yes", Prepacked: "no", TaxableRs: "90000", RatePct: "0"}}
	if code, c := call(t, s, "POST", "/api/checks", map[string]any{"movement": loose}); code != 200 || c["verdict"].(map[string]any)["outcome"] != "not_needed" {
		t.Fatalf("save: %v", c)
	}
	var rice agriewb.Entry
	s.store.Read(func(d *agriewb.Data) { rice = d.EntryMap()["10/2025:67"] })
	rice.To = "2026-12-31"
	code, r := call(t, s, "PUT", "/api/entry?dry=1", rice)
	if code != 200 || r["saved"] != false || len(r["staleChecks"].([]any)) != 1 {
		t.Fatalf("dry run: %v", r)
	}
	s.store.Read(func(d *agriewb.Data) {
		if d.EntryMap()["10/2025:67"].To != "" {
			t.Fatal("a dry run saved")
		}
	})
	if code, _ := call(t, s, "PUT", "/api/entry", rice); code != 200 {
		t.Fatal("save")
	}
}

// A damaged or emptied data file is refused, never opened as a new start.
func TestDamagedFile(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{"empty": "", "cut": `{"params":{"thresholdPaise":50`, "no-list": `{"params":{"thresholdPaise":5000000,"weighbridgeKm":20,"packLimitMilli":25000,"maxDocAgeDays":180,"listFrom":"2025-09-22"},"entries":[]}`} {
		p := filepath.Join(dir, name+".json")
		_ = os.WriteFile(p, []byte(content), 0o600)
		if _, err := OpenStore(p); err == nil {
			t.Errorf("%s file opened", name)
		}
	}
}

// A refused write leaves memory and disk as they were.
func TestFailedWriteKeepsState(t *testing.T) {
	s, _ := testServer(t)
	if code, _ := call(t, s, "PUT", "/api/state-limit", map[string]any{"state": 29, "limitRs": "100000", "source": ""}); code != 422 {
		t.Fatal("a limit with no source must be refused")
	}
	s.store.Read(func(d *agriewb.Data) {
		if len(d.StateLimits) != 0 {
			t.Fatal("refused limit kept in memory")
		}
	})
}

// Reviewer: an entry in the data file that the engine cannot read safely is
// refused at start-up. "Unclear" (capital U) for de-oiled rice bran fell through
// to "excused" and gave "no e-way bill needed" for a load of it.
func TestDamagedEntryRefused(t *testing.T) {
	d, err := agriewb.NewData()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, edit := range map[string]func(*agriewb.Data){
		"bad-cake":  func(x *agriewb.Data) { x.Entries[len(x.Entries)-3].DeoiledCake = "Unclear" },
		"no-from":   func(x *agriewb.Data) { x.Entries[0].From = "" },
		"duplicate": func(x *agriewb.Data) { x.Entries = append(x.Entries, x.Entries[0]) },
	} {
		raw, _ := json.Marshal(d)
		x := &agriewb.Data{}
		_ = json.Unmarshal(raw, x)
		edit(x)
		raw, _ = json.Marshal(x)
		p := filepath.Join(dir, name+".json")
		_ = os.WriteFile(p, raw, 0o600)
		if _, err := OpenStore(p); err == nil {
			t.Errorf("%s: damaged entry opened", name)
		}
	}
}

// Reviewer: the weighbridge distance is read strictly; parseInt made 20.5 km
// into 20 km and so into "no e-way bill needed" under clause (n).
func TestUIReadsWeighbridgeKmStrictly(t *testing.T) {
	raw, err := webFiles.ReadFile("web/assets/app.js")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `parseInt(byId("m-weigh-km")`) {
		t.Fatal("the weighbridge distance must not be truncated with parseInt")
	}
}

func TestUIServed(t *testing.T) {
	s, _ := testServer(t)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Content-Security-Policy") {
		t.Fatal("index")
	}
}
