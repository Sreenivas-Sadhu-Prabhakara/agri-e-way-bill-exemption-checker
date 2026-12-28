package agriewb

import (
	"strings"
	"testing"
)

// confirmedSeed is the built-in list with every entry marked confirmed, so a
// test can choose which ones to leave unconfirmed.
func confirmedSeed(t *testing.T, unconfirmed ...string) map[string]Entry {
	t.Helper()
	seed, err := SeedEntries()
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]Entry{}
	for _, e := range seed {
		e.Confirmed = true
		for _, k := range unconfirmed {
			if e.Key == k {
				e.Confirmed = false
			}
		}
		m[e.Key] = e
	}
	return m
}

const (
	rice    = "10/2025:67"
	paneer  = "10/2025:17"
	feed    = "10/2025:105"
	deRice  = "10/2025:106"
	isabgol = "10/2025:87A"
)

// karnatakaToTN is a movement between States, so no State limit is involved.
func move(lines ...Line) Movement {
	return Movement{Date: "2026-12-10", FromState: 29, ToState: 33, Mode: "road", Purpose: "supply", Lines: lines}
}

func loose(key, rs string) Line {
	return Line{EntryKey: key, Matches: "yes", Prepacked: "no", TaxableRs: rs, RatePct: "0"}
}

func decide(t *testing.T, m Movement, entries map[string]Entry) Verdict {
	t.Helper()
	v, err := Decide(m, entries, nil, DefaultParams())
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// Risk 1: the pre-packaged test is the pack (retail, LM declarations, not
// more than 25 kg), never the brand, and "not sure" never reads as exempt.
func TestPrepackBoundary(t *testing.T) {
	e := confirmedSeed(t)
	cases := []struct {
		pre, qty, unit, want string
	}{
		{"yes", "25", "kg", "taxable"},     // exactly 25 kg is "not more than 25 kg"
		{"yes", "25.000", "kg", "taxable"}, // same, typed differently
		{"yes", "25.001", "kg", "exempt"},  // one gram over: not pre-packaged and labelled
		{"yes", "50", "kg", "exempt"},      // a labelled 50 kg sack is still exempt
		{"yes", "1", "l", "taxable"},
		{"yes", "", "kg", "open"},
		{"yes", "25", "", "open"},
		{"no", "", "", "exempt"},
		{"unsure", "", "", "open"},
		{"", "", "", "open"},
	}
	for _, c := range cases {
		l := Line{EntryKey: rice, Matches: "yes", Prepacked: c.pre, PackQty: c.qty, PackUnit: c.unit, TaxableRs: "1000", RatePct: "0"}
		if c.want == "taxable" {
			l.RatePct = "5"
		}
		v := decide(t, move(l), e)
		if got := v.Lines[0].Status; got != c.want {
			t.Errorf("prepacked=%q %s %s: status %s, want %s (%v)", c.pre, c.qty, c.unit, got, c.want, v.Lines[0].Reasons)
		}
	}
	// Paneer is exempt "whether or not pre-packaged and labelled": no pack question.
	v := decide(t, move(Line{EntryKey: paneer, Matches: "yes", Prepacked: "yes", PackQty: "1", PackUnit: "kg", TaxableRs: "80000", RatePct: "0"}), e)
	if v.Outcome != NotNeeded || v.Lines[0].Status != "exempt" {
		t.Fatalf("paneer: %s %s", v.Outcome, v.Lines[0].Status)
	}
	if _, err := ParseMilli("25.0004"); err == nil {
		t.Fatal("a fourth decimal place must be refused, not rounded to 25 kg")
	}
}

// Risk 2: an exemption read from an entry nobody has checked against the
// notification, or an entry not in force on the date, never clears a bill.
func TestUnconfirmedAndOutOfForce(t *testing.T) {
	m := move(loose(rice, "100000"))
	if v := decide(t, m, confirmedSeed(t, rice)); v.Outcome != TreatAsNeeded || len(v.Open) != 1 {
		t.Fatalf("unconfirmed rice: %s open=%v", v.Outcome, v.Open)
	}
	v := decide(t, m, confirmedSeed(t))
	if v.Outcome != NotNeeded || !strings.Contains(v.Basis[0], "138(14)(e)") {
		t.Fatalf("confirmed loose rice: %s %v", v.Outcome, v.Basis)
	}
	if v.Carry == "" || !strings.Contains(v.Carry, "bill of supply") {
		t.Fatalf("an exempt verdict must say what to carry: %q", v.Carry)
	}
	// Before 22 September 2025 the list was 2/2017, which the tool does not hold.
	m.Date = "2025-09-21"
	if v := decide(t, m, confirmedSeed(t)); v.Outcome != TreatAsNeeded || !strings.Contains(v.Lines[0].Reasons[0], "2/2017") {
		t.Fatalf("pre-list date: %s %v", v.Outcome, v.Lines[0].Reasons)
	}
	// Isabgol joined the list on 1 November 2026 (S.No. 87A).
	is := move(Line{EntryKey: isabgol, Matches: "yes", TaxableRs: "90000", RatePct: "0"})
	is.Date = "2026-10-31"
	if v := decide(t, is, confirmedSeed(t)); v.Outcome != TreatAsNeeded {
		t.Fatalf("isabgol a day early: %s", v.Outcome)
	}
	is.Date = "2026-11-01"
	if v := decide(t, is, confirmedSeed(t)); v.Outcome != NotNeeded {
		t.Fatalf("isabgol on the day: %s", v.Outcome)
	}
}

// Risk 2b: goods not in the tool's data say so; they are neither "exempt"
// nor silently "taxable", and an unknown entry key is refused.
func TestNotInData(t *testing.T) {
	e := confirmedSeed(t)
	v := decide(t, move(Line{Goods: "Cardamom", TaxableRs: "100000", RatePct: "5"}), e)
	if v.Outcome != TreatAsNeeded || v.Lines[0].Status != "open" || !strings.Contains(v.Lines[0].Reasons[0], "Not in this tool's data") {
		t.Fatalf("unlisted goods: %s %v", v.Outcome, v.Lines[0].Reasons)
	}
	if v := decide(t, move(Line{Goods: "Cardamom", TaxableRs: "10000", RatePct: "5"}), e); v.Outcome != NotNeeded {
		t.Fatalf("unlisted but small: %s", v.Outcome)
	}
	if _, err := Decide(move(loose("10/2025:9999", "10")), e, nil, DefaultParams()); err == nil {
		t.Fatal("an unknown entry key must be refused, not read as not-in-list")
	}
	if _, err := Decide(move(Line{EntryKey: rice, Matches: "maybe", TaxableRs: "1"}), e, nil, DefaultParams()); err == nil {
		t.Fatal("an answer outside yes/no/unsure must be refused")
	}
	// Goods that do not fit the entry's words (roasted, frozen ...) are not exempt under it.
	l := loose(rice, "100000")
	l.Matches = "no"
	if v := decide(t, move(l), e); v.Outcome != TreatAsNeeded || v.Lines[0].Status != "open" {
		t.Fatalf("not matching the entry: %s", v.Outcome)
	}
}

// Risk 3: the value test — tax included, strictly "exceeding", exempt lines
// left out only on a mixed document, exact to the paisa.
func TestValueThreshold(t *testing.T) {
	e := confirmedSeed(t)
	// 47,619.05 + IGST 5% (2,380.9525 → 2,380.95 half up) = 50,000.00: not exceeding.
	at := Line{Goods: "Rice, 10 kg retail packs", EntryKey: rice, Matches: "yes", Prepacked: "yes", PackQty: "10", PackUnit: "kg", TaxableRs: "47619.05", RatePct: "5"}
	v := decide(t, move(at), e)
	if v.Value != 5000000 || v.Outcome != NotNeeded {
		t.Fatalf("at the limit: value %s outcome %s", v.Value.Rupees(), v.Outcome)
	}
	at.TaxableRs = "47619.06" // tax 2,380.953 → 2,380.95; value 50,000.01
	if v := decide(t, move(at), e); v.Value != 5000001 || v.Outcome != Needed {
		t.Fatalf("a paisa over: value %s outcome %s", v.Value.Rupees(), v.Outcome)
	}
	// Mixed document: ₹40,000 loose rice (exempt) + ₹30,000 packed rice at 5%.
	at.TaxableRs = "30000"
	v = decide(t, move(loose(rice, "40000"), at), e)
	if v.Value != 3150000 || v.ExcludedExempt != 4000000 || v.Outcome != NotNeeded {
		t.Fatalf("mixed: value %s excluded %s outcome %s", v.Value.Rupees(), v.ExcludedExempt.Rupees(), v.Outcome)
	}
	if v.Lines[0].Counted || !v.Lines[1].Counted {
		t.Fatal("the exempt line must be shown as left out and the taxable one as counted")
	}
	// Intra-State: CGST and SGST each rounded, 2.5% of 100.01 = 2.50025 → 2.50 each.
	intra := move(Line{Goods: "x", TaxableRs: "100.01", RatePct: "5"})
	intra.ToState = 29
	v = decide(t, intra, e)
	if v.Lines[0].CGST != 250 || v.Lines[0].SGST != 250 || v.Value != 10501 {
		t.Fatalf("intra tax: %d %d %d", v.Lines[0].CGST, v.Lines[0].SGST, v.Value)
	}
	if _, err := Decide(move(Line{Goods: "x", TaxableRs: "10.005", RatePct: "5"}), e, nil, DefaultParams()); err == nil {
		t.Fatal("a third decimal place of rupees must be refused")
	}
	if _, err := Decide(move(Line{Goods: "x", RatePct: "5"}), e, nil, DefaultParams()); err == nil {
		t.Fatal("a missing value must be refused, not read as zero")
	}
}

// Risk 3b: inside a State, an unset State limit is said out loud; a set one is used.
func TestStateLimit(t *testing.T) {
	e := confirmedSeed(t)
	m := move(Line{Goods: "Turmeric powder", TaxableRs: "75000", RatePct: "5"})
	m.ToState = 29
	v := decide(t, m, e)
	if v.Outcome != TreatAsNeeded && v.Outcome != Needed {
		t.Fatalf("no State limit set: %s", v.Outcome)
	}
	if len(v.Caveats) == 0 || !strings.Contains(v.Caveats[0], "No limit for Karnataka") {
		t.Fatalf("the unset State limit must be a caveat: %v", v.Caveats)
	}
	small := m
	small.Lines = []Line{{Goods: "Turmeric powder", TaxableRs: "10000", RatePct: "5"}}
	if v := decide(t, small, e); v.Outcome != NotNeeded || !strings.Contains(strings.Join(v.Caveats, " "), "No limit for Karnataka") {
		t.Fatalf("a small intra-State value still carries the caveat: %s %v", v.Outcome, v.Caveats)
	}
	limits := map[int]StateLimit{29: {State: 29, LimitPaise: 10000000, Source: "test"}}
	v, err := Decide(m, e, limits, DefaultParams())
	if err != nil {
		t.Fatal(err)
	}
	if v.Threshold != 10000000 || v.Outcome != NotNeeded || !strings.Contains(v.ThresholdBasis, "Karnataka") {
		t.Fatalf("State limit set: %s %s %s", v.Threshold.Rupees(), v.Outcome, v.ThresholdBasis)
	}
	// The State limit applies only inside the State.
	if v, _ := Decide(move(m.Lines...), e, limits, DefaultParams()); v.Threshold != 5000000 {
		t.Fatalf("between States the Rule 138(1) figure applies: %s", v.Threshold.Rupees())
	}
}

// Risk 4: overrides that cut the other way — de-oiled cake, inter-State job
// work below the limit — and the ones that excuse a whole movement.
func TestOverrides(t *testing.T) {
	e := confirmedSeed(t)
	cake := Line{EntryKey: feed, Matches: "yes", DeoiledCake: "yes", TaxableRs: "60000", RatePct: "0"}
	v := decide(t, move(cake), e)
	if v.Outcome != Needed || v.Lines[0].Status != "exempt" || v.Lines[0].Covered {
		t.Fatalf("de-oiled cake: %s %s covered=%v", v.Outcome, v.Lines[0].Status, v.Lines[0].Covered)
	}
	cake.DeoiledCake = "no"
	if v := decide(t, move(cake), e); v.Outcome != NotNeeded {
		t.Fatalf("cattle feed that is not de-oiled cake: %s", v.Outcome)
	}
	cake.DeoiledCake = "unsure"
	if v := decide(t, move(cake), e); v.Outcome != TreatAsNeeded || len(v.Open) != 1 {
		t.Fatalf("unsure about cake: %s %v", v.Outcome, v.Open)
	}
	if v := decide(t, move(Line{EntryKey: deRice, Matches: "yes", TaxableRs: "60000", RatePct: "0"}), e); v.Outcome != TreatAsNeeded {
		t.Fatalf("de-oiled rice bran (unsettled): %s", v.Outcome)
	}

	job := move(Line{Goods: "Rice in 10 kg retail packs", EntryKey: rice, Matches: "yes", Prepacked: "yes", PackQty: "10", PackUnit: "kg", TaxableRs: "10000", RatePct: "5"})
	job.Purpose = "jobwork"
	if v := decide(t, job, e); v.Outcome != Needed || !strings.Contains(strings.Join(v.Basis, " "), "job worker") {
		t.Fatalf("inter-State job work under the limit: %s %v", v.Outcome, v.Basis)
	}
	job.ToState = 29
	if v := decide(t, job, e); v.Outcome != NotNeeded {
		t.Fatalf("job work inside one State under the limit: %s", v.Outcome)
	}
	job.ToState, job.Lines = 33, []Line{loose(rice, "10000")}
	if v := decide(t, job, e); v.Outcome != NotNeeded {
		t.Fatalf("exempt goods to a job worker: Rule 138(14) applies notwithstanding: %s", v.Outcome)
	}

	big := move(Line{Goods: "Atta, 5 kg packs", EntryKey: "10/2025:70", Matches: "yes", Prepacked: "yes", PackQty: "5", PackUnit: "kg", TaxableRs: "500000", RatePct: "5"})
	big.Mode = "nonmotor"
	if v := decide(t, big, e); v.Outcome != NotNeeded || !strings.Contains(v.Basis[0], "138(14)(b)") {
		t.Fatalf("non-motorised: %s %v", v.Outcome, v.Basis)
	}
	big.Mode, big.Weighbridge, big.WeighbridgeKm = "road", true, 20
	if v := decide(t, big, e); v.Outcome != NotNeeded || !strings.Contains(v.Carry, "Rule 55") {
		t.Fatalf("weighbridge at 20 km: %s %q", v.Outcome, v.Carry)
	}
	big.WeighbridgeKm = 21
	if v := decide(t, big, e); v.Outcome != Needed {
		t.Fatalf("weighbridge at 21 km: %s", v.Outcome)
	}
	big.Weighbridge, big.NotifiedArea = false, "yes"
	if v := decide(t, big, e); v.Outcome != NotNeeded || len(v.Caveats) == 0 {
		t.Fatalf("State-notified area on the user's word must carry a caveat: %s %v", v.Outcome, v.Caveats)
	}
}

// Risk 4b: the falsely reassuring corner. A firm de-oiled cake line and an
// unsettled line: read the open line as taxable and the cake is left out of
// the value (₹20,000, no bill); read it as exempt and the whole ₹80,000
// counts. The answer must not be "not needed".
func TestOpenLineCannotHideCake(t *testing.T) {
	e := confirmedSeed(t)
	v := decide(t, move(
		Line{EntryKey: feed, Matches: "yes", DeoiledCake: "yes", TaxableRs: "60000", RatePct: "0"},
		Line{Goods: "Something not in the list", TaxableRs: "20000", RatePct: "0"},
	), e)
	if v.Outcome != TreatAsNeeded {
		t.Fatalf("got %s, value %s", v.Outcome, v.Value.Rupees())
	}
	if !strings.Contains(strings.Join(v.Why, " "), "80,000.00") {
		t.Fatalf("the larger value must be explained: %v", v.Why)
	}
}

func TestRates(t *testing.T) {
	e := confirmedSeed(t)
	l := Line{Goods: "Fly ash bricks", TaxableRs: "1000", RatePct: "12"}
	if _, err := Decide(move(l), e, nil, DefaultParams()); err == nil {
		t.Fatal("12% after 22 September 2025 must need the user's check")
	}
	l.OldSlabChecked = true
	if _, err := Decide(move(l), e, nil, DefaultParams()); err != nil {
		t.Fatal(err)
	}
	l.RatePct = "7"
	if _, err := Decide(move(l), e, nil, DefaultParams()); err == nil {
		t.Fatal("an unknown rate must be refused")
	}
	old := move(Line{Goods: "x", TaxableRs: "1000", RatePct: "12"})
	old.Date = "2025-08-01"
	if _, err := Decide(old, e, nil, DefaultParams()); err != nil {
		t.Fatalf("12%% was a normal rate before the change: %v", err)
	}
	// A rate on an exempt line, or 0% on a packed one, is a warning.
	v := decide(t, move(Line{EntryKey: rice, Matches: "yes", Prepacked: "no", TaxableRs: "1000", RatePct: "5"}), e)
	if len(v.Lines[0].Warnings) == 0 {
		t.Fatal("GST charged on an exempt line must be questioned")
	}
}

func TestBadInput(t *testing.T) {
	e := confirmedSeed(t)
	for name, m := range map[string]Movement{
		"no lines":   {Date: "2026-12-10", FromState: 29, ToState: 33, Mode: "road", Purpose: "supply"},
		"bad date":   {Date: "10/12/2026", FromState: 29, ToState: 33, Mode: "road", Purpose: "supply", Lines: []Line{loose(rice, "1")}},
		"no state":   {Date: "2026-12-10", FromState: 0, ToState: 33, Mode: "road", Purpose: "supply", Lines: []Line{loose(rice, "1")}},
		"bad mode":   {Date: "2026-12-10", FromState: 29, ToState: 33, Mode: "Road", Purpose: "supply", Lines: []Line{loose(rice, "1")}},
		"weigh no k": {Date: "2026-12-10", FromState: 29, ToState: 33, Mode: "road", Purpose: "supply", Weighbridge: true, Lines: []Line{loose(rice, "1")}},
	} {
		if _, err := Decide(m, e, nil, DefaultParams()); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestSeed(t *testing.T) {
	seed, err := SeedEntries()
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]bool{}
	for _, e := range seed {
		if e.Confirmed {
			t.Errorf("%s ships confirmed; every seeded entry must start unconfirmed", e.Key)
		}
		if keys[e.Key] {
			t.Errorf("duplicate key %s", e.Key)
		}
		keys[e.Key] = true
	}
	for _, k := range []string{rice, paneer, feed, deRice, isabgol} {
		if !keys[k] {
			t.Errorf("seed is missing %s", k)
		}
	}
	m := map[string]Entry{}
	for _, e := range seed {
		m[e.Key] = e
	}
	if !m[rice].PrepackTest || m[paneer].PrepackTest || m[feed].DeoiledCake != "ask" || m[isabgol].From != "2026-11-01" {
		t.Fatal("seed tests read wrongly from the notification text")
	}
}

func TestINR(t *testing.T) {
	if inr(12000001) != "1,20,000.01" || inr(4830000) != "48,300.00" {
		t.Fatal(inr(12000001), inr(4830000))
	}
}

func TestRupeesShort(t *testing.T) {
	for p, want := range map[Paise]string{5000000: "50,000", 10000000: "1,00,000", 12345678900: "12,34,56,789", 5000001: "50,000.01", 0: "0"} {
		if got := rupeesShort(p); got != want {
			t.Errorf("%d: %s, want %s", p, got, want)
		}
	}
}
