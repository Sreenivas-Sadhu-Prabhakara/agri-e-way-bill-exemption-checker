package agriewb

import (
	"errors"
	"fmt"
	"strings"
)

// Params are the figures the verdict depends on. Each one comes from the text
// of a rule quoted in the README, is shown in Settings, and can be changed
// there, because the notified figure is what counts, not this file. A saved
// check keeps a copy of the figures it was decided on.
type Params struct {
	// ThresholdPaise: Rule 138(1) — "consignment value exceeding fifty
	// thousand rupees". Used for movement between States, and inside a State
	// that has no limit of its own set under StateLimits.
	ThresholdPaise Paise `json:"thresholdPaise"`
	// WeighbridgeKm: Rule 138(14)(n) — "upto a distance of twenty
	// kilometers" to a weighbridge and back.
	WeighbridgeKm int `json:"weighbridgeKm"`
	// PackLimitMilli: Explanation (ii) to the Schedule of Notification
	// 10/2025 — "not more than 25 kg or 25 litre" — in grams or millilitres.
	PackLimitMilli int64 `json:"packLimitMilli"`
	// MaxDocAgeDays: the portal refuses an invoice or challan older than
	// this when the bill is generated (180 days from 1 January 2025).
	MaxDocAgeDays int `json:"maxDocAgeDays"`
	// ListFrom: the first day Notification 10/2025 applies. Before it the
	// list was Notification 2/2017, which this tool does not hold.
	ListFrom string `json:"listFrom"`
}

// DefaultParams are the figures the tool starts with.
func DefaultParams() Params {
	return Params{ThresholdPaise: 5000000, WeighbridgeKm: 20, PackLimitMilli: 25000, MaxDocAgeDays: 180, ListFrom: "2025-09-22"}
}

// Validate refuses figures the arithmetic cannot use.
func (p Params) Validate() error {
	switch {
	case p.ThresholdPaise < 0:
		return errors.New("the value limit cannot be negative")
	case p.WeighbridgeKm < 0 || p.WeighbridgeKm > 1000:
		return errors.New("the weighbridge distance must be 0 to 1000 km")
	case p.PackLimitMilli < 1:
		return errors.New("the pack-size limit must be above zero")
	case p.MaxDocAgeDays < 0:
		return errors.New("the document age limit cannot be negative; 0 means no limit")
	}
	if _, err := ParseDay(p.ListFrom); err != nil {
		return fmt.Errorf("first day of the exemption list: %w", err)
	}
	return nil
}

// StateLimit is a State's own value limit for movement inside that State.
// The tool ships none: the limits were not collected and differ by State.
type StateLimit struct {
	State      int    `json:"state"`
	LimitPaise Paise  `json:"limitPaise"`
	Source     string `json:"source"`
	SetOn      string `json:"setOn"`
}

// Validate refuses a State limit with no source or an unknown State.
func (s StateLimit) Validate() error {
	if _, ok := States[s.State]; !ok {
		return fmt.Errorf("%d is not a State code", s.State)
	}
	if s.LimitPaise < 0 {
		return errors.New("a limit cannot be negative")
	}
	if strings.TrimSpace(s.Source) == "" {
		return errors.New("say where the State's limit comes from (its notification or circular)")
	}
	return nil
}
