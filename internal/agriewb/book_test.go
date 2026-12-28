package agriewb

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

var noon = time.Date(2026, 12, 10, 12, 0, 0, 0, IST)

func packedRice(rs string) Line {
	return Line{Goods: "Sona masoori, 10 kg retail packs", EntryKey: rice, Matches: "yes", Prepacked: "yes",
		PackQty: "10", PackUnit: "kg", TaxableRs: rs, RatePct: "5", Qty: "1200", Unit: "KGS"}
}

func goodPartA() PartA {
	return PartA{SupplyType: "O", SubSupplyType: 1, DocType: "INV", DocNo: "FPO/24-25/118", DocDate: "2026-12-09",
		From:       Party{GSTIN: "29AABCU9603R1ZJ", Name: "Seller FPO", Place: "Mandya", PIN: "571401"},
		To:         Party{GSTIN: "33AAACR5055K1ZE", Name: "Buyer", Place: "Hosur", PIN: "635109"},
		DistanceKm: 160, VehicleNo: "ka 11 ab 1234"}
}

func newBook(t *testing.T) *Data {
	t.Helper()
	d, err := NewData()
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// Risk 5: "prepared" is never "generated"; the request matches the check to
// the paisa; an old or future document, a GSTIN from the wrong State or a
// wrong check character stops it.
func TestPrepareRequest(t *testing.T) {
	d := newBook(t)
	c, err := d.SaveCheck(move(packedRice("80000")), "trip 7", noon)
	if err != nil {
		t.Fatal(err)
	}
	if c.Verdict.Outcome != Needed {
		t.Fatalf("packed rice ₹80,000 + 5%%: %s", c.Verdict.Outcome)
	}
	req, issues, err := d.Prepare(c.ID, goodPartA(), noon)
	if err != nil || req == nil {
		t.Fatalf("prepare: %v %v", err, issues)
	}
	// 80,000 + IGST 4,000 = 84,000; HSN from the entry; DD/MM/YYYY date; vehicle normalised.
	if req.TotalValue != "80000.00" || req.IgstValue != "4000.00" || req.TotInvValue != "84000.00" || req.CgstValue != "0.00" {
		t.Fatalf("values: %+v", req)
	}
	if req.ItemList[0].HsnCode != "1006" || req.ItemList[0].IgstRate != "5" || req.DocDate != "09/12/2026" || req.VehicleNo != "KA11AB1234" || req.TransMode != "1" {
		t.Fatalf("fields: %+v %+v", req, req.ItemList[0])
	}
	got := d.Checks[0].Events
	if len(got) != 1 || got[0].Kind != "prepared" || !strings.Contains(got[0].Note, "Nothing was sent") {
		t.Fatalf("events: %+v", got)
	}
	raw, _ := json.Marshal(req)
	for _, f := range []string{`"supplyType":"O"`, `"fromStateCode":29`, `"toStateCode":33`, `"itemList":[`} {
		if !strings.Contains(string(raw), f) {
			t.Errorf("request body is missing %s", f)
		}
	}

	bad := func(mut func(*PartA), field string) {
		t.Helper()
		a := goodPartA()
		mut(&a)
		_, issues, _ := d.Prepare(c.ID, a, noon)
		for _, i := range issues {
			if i.Level == "error" && i.Field == field {
				return
			}
		}
		t.Errorf("expected an error on %s, got %+v", field, issues)
	}
	bad(func(a *PartA) { a.DocDate = "2026-12-11" }, "docDate")            // tomorrow
	bad(func(a *PartA) { a.DocDate = "2026-06-12" }, "docDate")            // 181 days old
	bad(func(a *PartA) { a.From.GSTIN = "29AABCU9603R1ZK" }, "from.gstin") // check character
	bad(func(a *PartA) { a.To.GSTIN = "29AABCU9603R1ZJ" }, "to.gstin")     // Karnataka GSTIN, Tamil Nadu destination
	bad(func(a *PartA) { a.From.PIN = "57140" }, "from.pin")
	bad(func(a *PartA) { a.DistanceKm = 0 }, "distanceKm")
	a := goodPartA()
	a.DocDate = "2026-06-13" // 180 days: still accepted
	if _, issues, _ := d.Prepare(c.ID, a, noon); Blocking(issues) {
		t.Fatalf("a 180-day-old document is within the limit: %+v", issues)
	}
	// Near midnight UTC it is already the next day in India.
	late := time.Date(2026, 12, 10, 19, 0, 0, 0, time.UTC) // 00:30 IST on the 11th
	a = goodPartA()
	a.DocDate = "2026-12-11"
	if _, issues, _ := d.Prepare(c.ID, a, late); Blocking(issues) {
		t.Fatalf("today in India is the 11th: %+v", issues)
	}
}

func TestPrepareRefusesWhatIsNotNeeded(t *testing.T) {
	d := newBook(t)
	c, _ := d.SaveCheck(move(packedRice("20000")), "", noon)
	if _, issues, _ := d.Prepare(c.ID, goodPartA(), noon); !Blocking(issues) {
		t.Fatal("a check that needs no bill must not prepare one unasked")
	}
	a := goodPartA()
	a.Voluntary = true
	if req, _, _ := d.Prepare(c.ID, a, noon); req == nil {
		t.Fatal("voluntary generation must be allowed")
	}
	// A line whose entry covers several headings needs the user's own HSN.
	m := move(Line{EntryKey: feed, Matches: "yes", DeoiledCake: "yes", TaxableRs: "60000", RatePct: "0", Qty: "10", Unit: "QTL"})
	c2, _ := d.SaveCheck(m, "", noon)
	if _, issues, _ := d.Prepare(c2.ID, goodPartA(), noon); !Blocking(issues) || !strings.Contains(issues[len(issues)-1].Msg+issues[0].Msg+strings.Join(fieldMsgs(issues), " "), "HSN") {
		t.Fatalf("multi-heading entry without HSN: %+v", issues)
	}
}

func fieldMsgs(is []Issue) []string {
	out := []string{}
	for _, i := range is {
		out = append(out, i.Msg)
	}
	return out
}

func TestRecordEWB(t *testing.T) {
	d := newBook(t)
	c, _ := d.SaveCheck(move(packedRice("80000")), "", noon)
	if err := d.RecordEWB(c.ID, "123456789012", noon); err == nil {
		t.Fatal("a number before anything was prepared must be refused")
	}
	if _, _, err := d.Prepare(c.ID, goodPartA(), noon); err != nil {
		t.Fatal(err)
	}
	for _, no := range []string{"12345678901", "1234567890123", "12345678901A"} {
		if err := d.RecordEWB(c.ID, no, noon); err == nil {
			t.Errorf("%s accepted", no)
		}
	}
	for _, no := range []string{"123456789012", "12345678901234", "012345678901"} { // text: a leading zero survives
		if err := d.RecordEWB(c.ID, no, noon); err != nil {
			t.Errorf("%s refused: %v", no, err)
		}
	}
	if d.Checks[0].Events[3].EWBNo != "012345678901" {
		t.Fatalf("number not kept as text: %+v", d.Checks[0].Events)
	}
}

// Risk 6: correcting the list cannot rewrite a saved answer, and the user is
// told which saved checks were decided on the old wording.
func TestEntryCorrectionNamesOldChecks(t *testing.T) {
	d := newBook(t)
	key := rice
	if err := d.ConfirmEntry(key, 1, "Gazette copy", noon); err != nil {
		t.Fatal(err)
	}
	c1, _ := d.SaveCheck(move(loose(rice, "100000")), "", noon)
	if c1.Verdict.Outcome != NotNeeded {
		t.Fatalf("confirmed loose rice: %s", c1.Verdict.Outcome)
	}
	e := d.EntryMap()[key]
	e.Text = "Rice, other than pre-packaged and labelled (corrected)"
	stale, err := d.PutEntry(e, true)
	if err != nil || len(stale) != 1 || stale[0] != 1 {
		t.Fatalf("dry run: %v %v", stale, err)
	}
	if d.EntryMap()[key].Version != 1 {
		t.Fatal("a dry run must change nothing")
	}
	if _, err := d.PutEntry(e, false); err != nil {
		t.Fatal(err)
	}
	now := d.EntryMap()[key]
	if now.Version != 2 || now.Confirmed {
		t.Fatalf("a correction must bump the version and clear confirmation: %+v", now)
	}
	if d.Checks[0].Verdict.Lines[0].Entry.Version != 1 || d.Checks[0].Verdict.Outcome != NotNeeded {
		t.Fatal("the saved check must keep the entry it was decided on")
	}
	if err := d.ConfirmEntry(key, 1, "x", noon); err == nil {
		t.Fatal("confirming a version the user did not see must be refused")
	}
	if err := d.ConfirmEntry(key, 2, "", noon); err == nil {
		t.Fatal("a confirmation must say what it was compared with")
	}
	if _, err := d.PutEntry(now, false); err == nil {
		t.Fatal("an unchanged entry is not a correction")
	}
	dup := Entry{Key: "mine:67", Notification: "10/2025-Central Tax (Rate)", Serial: " 67", HSN: "1006", Text: "x", DeoiledCake: "no", From: "2025-09-22", Source: "me"}
	if _, err := d.PutEntry(dup, false); err == nil {
		t.Fatal("a second entry for the same serial number must be refused")
	}
}

func TestStateLimitsAndParams(t *testing.T) {
	d := newBook(t)
	if err := d.SetStateLimit(StateLimit{State: 29, LimitPaise: 10000000}, false, noon); err == nil {
		t.Fatal("a State limit needs a source")
	}
	if err := d.SetStateLimit(StateLimit{State: 29, LimitPaise: 10000000, Source: "State notification"}, false, noon); err != nil {
		t.Fatal(err)
	}
	if err := d.SetStateLimit(StateLimit{State: 29, LimitPaise: -1, Source: "x"}, false, noon); err == nil || len(d.StateLimits) != 1 {
		t.Fatal("a refused update must leave the old limit in place")
	}
	if err := d.SetStateLimit(StateLimit{State: 29}, true, noon); err != nil || len(d.StateLimits) != 0 {
		t.Fatal("clear")
	}
	p := DefaultParams()
	p.ListFrom = "soon"
	if err := d.SetParams(p); err == nil {
		t.Fatal("bad params accepted")
	}
}
