package agriewb

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Data is everything the tool keeps: the figures, the exemption list (the
// operator's own copy), State limits, and the saved checks.
//
// Saved checks are append-only: there is no edit and no delete. Each keeps a
// copy of the entries and figures it was decided on, so correcting the list
// later cannot rewrite an old answer; the tool names the old checks instead.
type Data struct {
	Params      Params       `json:"params"`
	Entries     []Entry      `json:"entries"`
	StateLimits []StateLimit `json:"stateLimits"`
	Checks      []SavedCheck `json:"checks"`
}

// SavedCheck is one recorded check. RecordedAt is when it was saved; the
// movement's own date is in Movement.Date, and the two are kept apart.
type SavedCheck struct {
	ID         int         `json:"id"`
	RecordedAt string      `json:"recordedAt"`
	Ref        string      `json:"ref"` // the user's own reference, e.g. a lot or trip number
	Movement   Movement    `json:"movement"`
	Verdict    Verdict     `json:"verdict"`
	Events     []Event     `json:"events"`
	Prepared   *GenRequest `json:"prepared,omitempty"`
}

// Event is something that happened to a saved check after it was saved:
// "prepared" (the tool wrote a request body; nothing was sent) or
// "ewb_recorded" (the user typed in the number the portal gave them).
type Event struct {
	At    string `json:"at"`
	Kind  string `json:"kind"`
	EWBNo string `json:"ewbNo,omitempty"`
	Note  string `json:"note,omitempty"`
}

// NewData is a fresh store: the default figures and the built-in list.
func NewData() (*Data, error) {
	seed, err := SeedEntries()
	if err != nil {
		return nil, err
	}
	d := &Data{Params: DefaultParams(), Entries: seed}
	d.Normalise()
	return d, nil
}

// Normalise fills nil slices so the interface always gets arrays.
func (d *Data) Normalise() {
	if d.Entries == nil {
		d.Entries = []Entry{}
	}
	if d.StateLimits == nil {
		d.StateLimits = []StateLimit{}
	}
	if d.Checks == nil {
		d.Checks = []SavedCheck{}
	}
	for i := range d.Checks {
		if d.Checks[i].Events == nil {
			d.Checks[i].Events = []Event{}
		}
	}
}

// EntryMap indexes the list by key.
func (d *Data) EntryMap() map[string]Entry {
	m := make(map[string]Entry, len(d.Entries))
	for _, e := range d.Entries {
		m[e.Key] = e
	}
	return m
}

// LimitMap indexes the State limits by State.
func (d *Data) LimitMap() map[int]StateLimit {
	m := map[int]StateLimit{}
	for _, s := range d.StateLimits {
		m[s.State] = s
	}
	return m
}

// Decide runs the check against the current list and figures.
func (d *Data) Decide(m Movement) (Verdict, error) {
	return Decide(m, d.EntryMap(), d.LimitMap(), d.Params)
}

// SaveCheck decides the movement again (a verdict sent by the page is never
// trusted) and appends it.
func (d *Data) SaveCheck(m Movement, ref string, now time.Time) (SavedCheck, error) {
	v, err := d.Decide(m)
	if err != nil {
		return SavedCheck{}, err
	}
	c := SavedCheck{ID: len(d.Checks) + 1, RecordedAt: now.In(IST).Format(time.RFC3339), Ref: strings.TrimSpace(ref),
		Movement: m, Verdict: v, Events: []Event{}}
	d.Checks = append(d.Checks, c)
	return c, nil
}

func (d *Data) check(id int) (*SavedCheck, error) {
	if id < 1 || id > len(d.Checks) {
		return nil, fmt.Errorf("there is no saved check %d", id)
	}
	return &d.Checks[id-1], nil
}

// Prepare checks the Part A details against saved check id and, when
// nothing blocks, records that a request body was prepared. It returns the
// body, or the issues that stop it.
func (d *Data) Prepare(id int, a PartA, now time.Time) (*GenRequest, []Issue, error) {
	c, err := d.check(id)
	if err != nil {
		return nil, nil, err
	}
	issues := CheckPartA(a, c.Movement, c.Verdict, now, c.Verdict.Params)
	if Blocking(issues) {
		return nil, issues, nil
	}
	req := BuildRequest(a, c.Movement, c.Verdict)
	c.Prepared = &req
	c.Events = append(c.Events, Event{At: now.In(IST).Format(time.RFC3339), Kind: "prepared",
		Note: "Request body prepared by this tool. Nothing was sent to the e-way bill system."})
	return &req, issues, nil
}

// RecordEWB appends the e-way bill number the user got from the portal.
func (d *Data) RecordEWB(id int, no string, now time.Time) error {
	c, err := d.check(id)
	if err != nil {
		return err
	}
	no = strings.TrimSpace(no)
	if !ValidEWBNo(no) {
		return fmt.Errorf("an e-way bill number is %v digits; %q is not", EWBNoLengths, no)
	}
	if c.Prepared == nil {
		return errors.New("prepare the request for this check first, so the number is tied to the details it was generated for")
	}
	c.Events = append(c.Events, Event{At: now.In(IST).Format(time.RFC3339), Kind: "ewb_recorded", EWBNo: no,
		Note: "Number typed in by the user from the portal or their GSP."})
	return nil
}

// sameRule reports whether two versions of an entry read the same.
func sameRule(a, b Entry) bool {
	return a.Notification == b.Notification && a.Serial == b.Serial && a.HSN == b.HSN && a.Text == b.Text &&
		a.PrepackTest == b.PrepackTest && a.DeoiledCake == b.DeoiledCake && a.From == b.From && a.To == b.To && a.Source == b.Source
}

// StaleChecks lists the saved checks decided on an older version of entry
// key than version.
func (d *Data) StaleChecks(key string, version int) []int {
	out := []int{}
	for _, c := range d.Checks {
		for _, r := range c.Verdict.Lines {
			if r.Entry != nil && r.Entry.Key == key && r.Entry.Version < version {
				out = append(out, c.ID)
				break
			}
		}
	}
	return out
}

// PutEntry adds a new entry or corrects an existing one. A correction gets
// the next version and loses its confirmation. It returns the saved checks
// that were decided on the old version (they keep their old copy). With
// dryRun nothing changes; the caller shows the list before saving.
func (d *Data) PutEntry(e Entry, dryRun bool) ([]int, error) {
	e.Key = strings.TrimSpace(e.Key)
	e.Confirmed, e.ConfirmedOn, e.ConfirmedNote = false, "", ""
	if err := e.Validate(); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(d.Entries, func(x Entry) bool { return x.Key == e.Key })
	if i < 0 {
		e.Version = 1
		for _, x := range d.Entries {
			if x.Notification == e.Notification && MatchKey(x.Serial) == MatchKey(e.Serial) {
				return nil, fmt.Errorf("S.No. %s of %s is already in the list as %s; correct that entry instead", e.Serial, e.Notification, x.Key)
			}
		}
		if !dryRun {
			d.Entries = append(d.Entries, e)
		}
		return []int{}, nil
	}
	old := d.Entries[i]
	if sameRule(old, e) {
		return nil, errors.New("nothing changed")
	}
	e.Version = old.Version + 1
	stale := d.StaleChecks(e.Key, e.Version)
	if !dryRun {
		d.Entries[i] = e
	}
	return stale, nil
}

// ConfirmEntry marks an entry checked against the notification. version
// must be the one the user looked at, so a correction made meanwhile is not
// confirmed unseen.
func (d *Data) ConfirmEntry(key string, version int, note string, now time.Time) error {
	i := slices.IndexFunc(d.Entries, func(x Entry) bool { return x.Key == key })
	if i < 0 {
		return fmt.Errorf("no entry %q", key)
	}
	if d.Entries[i].Version != version {
		return fmt.Errorf("entry %s changed to version %d since you looked at it; reload and check it again", key, d.Entries[i].Version)
	}
	if strings.TrimSpace(note) == "" {
		return errors.New("say what you compared it with, e.g. \"Gazette copy of 10/2025, page 4\"")
	}
	d.Entries[i].Confirmed, d.Entries[i].ConfirmedOn, d.Entries[i].ConfirmedNote = true, Today(now), strings.TrimSpace(note)
	return nil
}

// SetStateLimit sets or, with clear, removes a State's own limit.
func (d *Data) SetStateLimit(s StateLimit, clear bool, now time.Time) error {
	if !clear {
		if err := s.Validate(); err != nil {
			return err
		}
	}
	d.StateLimits = slices.DeleteFunc(d.StateLimits, func(x StateLimit) bool { return x.State == s.State })
	if clear {
		return nil
	}
	s.SetOn = Today(now)
	d.StateLimits = append(d.StateLimits, s)
	slices.SortFunc(d.StateLimits, func(a, b StateLimit) int { return a.State - b.State })
	return nil
}

// SetParams replaces the figures.
func (d *Data) SetParams(p Params) error {
	if err := p.Validate(); err != nil {
		return err
	}
	d.Params = p
	return nil
}
