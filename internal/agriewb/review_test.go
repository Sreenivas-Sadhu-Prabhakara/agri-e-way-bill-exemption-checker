package agriewb

import (
	"strings"
	"testing"
)

// Reviewer: a comma is read only as a thousands separator (Indian 1,00,000 or
// international 100,000). "24,5" kg must never become 245 kg, which turned a
// labelled 24.5 kg retail pack into exempt goods and "no e-way bill needed".
func TestCommaOnlyAsThousands(t *testing.T) {
	for raw, want := range map[string]Paise{"1,00,000": 10000000, "100,000": 10000000, "12,34,567.50": 123456750, "₹ 48,000": 4800000, "1,000,000": 100000000} {
		if got, err := ParsePaise(raw); err != nil || got != want {
			t.Errorf("ParsePaise(%q) = %d, %v; want %d", raw, got, err, want)
		}
	}
	for _, raw := range []string{"1,5", "80,50", "1,00,00", "4,0000", ",5", "5,", "48000,50", "1.2,3", "1,2.5"} {
		if _, err := ParsePaise(raw); err == nil {
			t.Errorf("ParsePaise(%q) accepted", raw)
		}
	}
	if q, err := ParseMilli("1,250"); err != nil || q != 1250000 {
		t.Errorf("ParseMilli(1,250) = %d, %v", q, err)
	}
	for _, raw := range []string{"24,5", "0,5", "2,50"} {
		if _, err := ParseMilli(raw); err == nil || !strings.Contains(err.Error(), "comma") {
			t.Errorf("ParseMilli(%q) = %v; want a comma error", raw, err)
		}
	}
	// The verdict: rice in labelled 24.5 kg retail packs typed with a decimal comma.
	l := Line{EntryKey: rice, Matches: "yes", Prepacked: "yes", PackQty: "24,5", PackUnit: "kg", TaxableRs: "60000", RatePct: "5"}
	v := decide(t, move(l), confirmedSeed(t))
	if v.Outcome == NotNeeded || v.Lines[0].Status == "exempt" {
		t.Fatalf("24,5 kg read as exempt: %s %v", v.Outcome, v.Lines[0].Reasons)
	}
	if !strings.Contains(strings.Join(v.Lines[0].Reasons, " "), "comma") {
		t.Fatalf("the reason must say why the pack size was not read: %v", v.Lines[0].Reasons)
	}
}

// Reviewer: the weighbridge refusal tells the user to round up, because a
// 20.5 km trip is beyond clause (n)'s 20 km.
func TestWeighbridgeWholeKm(t *testing.T) {
	m := move(Line{Goods: "Copra", TaxableRs: "90000", RatePct: "5"})
	m.Weighbridge, m.WeighbridgeKm = true, 0
	if _, err := Decide(m, confirmedSeed(t), nil, DefaultParams()); err == nil || !strings.Contains(err.Error(), "rounded up") {
		t.Fatalf("got %v", err)
	}
	m.WeighbridgeKm = 21
	if v := decide(t, m, confirmedSeed(t)); v.Outcome == NotNeeded {
		t.Fatalf("21 km: %s", v.Outcome)
	}
}
