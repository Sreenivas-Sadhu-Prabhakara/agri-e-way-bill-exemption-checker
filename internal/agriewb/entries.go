package agriewb

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
)

// Entry is one serial number of a GST exemption list, held as the operator's
// own data. The tool ships a starting copy (seed.json) taken from a published
// reproduction of Notification 10/2025-Central Tax (Rate); every entry starts
// unconfirmed, and an exemption read from an unconfirmed entry never decides
// a verdict on its own (see Decide).
type Entry struct {
	// Key is stable across edits: "<notification short>:<serial>".
	Key string `json:"key"`
	// Version goes up by one each time the wording, dates or tests change.
	// A saved check keeps a copy of the version it was decided on.
	Version      int    `json:"version"`
	Notification string `json:"notification"`
	Serial       string `json:"serial"`
	HSN          string `json:"hsn"`
	// Text is column (3) of the Schedule, word for word where it could be.
	Text string `json:"text"`
	// PrepackTest: the entry exempts the goods only when they are not
	// "pre-packaged and labelled".
	PrepackTest bool `json:"prepackTest"`
	// DeoiledCake says how Rule 138(14)(e)'s "other than de-oiled cake"
	// meets this entry: "no" (not de-oiled cake), "ask" (the entry covers
	// de-oiled cake among other goods, so each line is asked), "unclear"
	// (whether the goods count as de-oiled cake is not settled here, so an
	// e-way bill is treated as needed).
	DeoiledCake string `json:"deoiledCake"`
	From        string `json:"from"` // first day in force, YYYY-MM-DD
	To          string `json:"to"`   // last day in force, "" = open
	Source      string `json:"source"`
	// Confirmed is set by the operator after comparing the entry with the
	// notification itself; any edit clears it.
	Confirmed     bool   `json:"confirmed"`
	ConfirmedOn   string `json:"confirmedOn,omitempty"`
	ConfirmedNote string `json:"confirmedNote,omitempty"`
}

//go:embed seed.json
var seedJSON []byte

// SeedEntries is the starting exemption list. It fails loudly if the
// embedded file is damaged rather than starting with an empty list, because
// an empty list makes every farm good look taxable.
func SeedEntries() ([]Entry, error) {
	var out []Entry
	if err := json.Unmarshal(seedJSON, &out); err != nil {
		return nil, fmt.Errorf("the built-in exemption list is damaged: %w", err)
	}
	if len(out) == 0 {
		return nil, errors.New("the built-in exemption list is empty")
	}
	for i := range out {
		if err := out[i].Validate(); err != nil {
			return nil, fmt.Errorf("built-in entry %s: %w", out[i].Key, err)
		}
	}
	return out, nil
}

// Validate refuses an entry the engine cannot read safely.
func (e Entry) Validate() error {
	switch {
	case strings.TrimSpace(e.Key) == "":
		return errors.New("an entry needs a key")
	case strings.TrimSpace(e.Serial) == "":
		return errors.New("an entry needs the serial number it has in the notification")
	case strings.TrimSpace(e.Notification) == "":
		return errors.New("an entry needs the notification it comes from")
	case strings.TrimSpace(e.Text) == "":
		return errors.New("an entry needs the description of goods from the notification")
	case strings.TrimSpace(e.HSN) == "":
		return errors.New("an entry needs its chapter, heading or tariff item (or 'Any chapter')")
	case e.DeoiledCake != "no" && e.DeoiledCake != "ask" && e.DeoiledCake != "unclear":
		return fmt.Errorf("de-oiled cake setting %q must be no, ask or unclear", e.DeoiledCake)
	case strings.TrimSpace(e.Source) == "":
		return errors.New("an entry needs a source: where its wording was taken from")
	}
	if _, err := ParseDay(e.From); err != nil {
		return fmt.Errorf("first day in force: %w", err)
	}
	if e.To != "" {
		if _, err := ParseDay(e.To); err != nil {
			return fmt.Errorf("last day in force: %w", err)
		}
		if e.To < e.From {
			return errors.New("the last day in force is before the first")
		}
	}
	return nil
}

// InForce reports whether the entry applies on day (YYYY-MM-DD).
func (e Entry) InForce(day string) bool {
	return day >= e.From && (e.To == "" || day <= e.To)
}

// Cite is how a verdict names the entry: "Notification 10/2025-Central Tax
// (Rate), S.No. 67 (HSN 1006)".
func (e Entry) Cite() string {
	return fmt.Sprintf("Notification %s, S.No. %s (%s)", e.Notification, e.Serial, e.HSN)
}

// MatchKey folds text for search and look-alike checks: lower case, letters
// and digits only, so "Rice ", "rice," and "R.I.C.E" all meet.
func MatchKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// IST is India Standard Time. "Today" for a movement in India is the Indian
// date whatever the computer's own zone is.
var IST = time.FixedZone("IST", 5*3600+1800)

// ParseDay reads a YYYY-MM-DD date.
func ParseDay(raw string) (time.Time, error) {
	t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(raw), IST)
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is not a date (YYYY-MM-DD)", raw)
	}
	return t, nil
}

// Today is the date in India now.
func Today(now time.Time) string { return now.In(IST).Format("2006-01-02") }
