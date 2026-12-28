package agriewb

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Movement is everything the user answers about one consignment.
type Movement struct {
	Date      string `json:"date"` // date of movement, YYYY-MM-DD
	FromState int    `json:"fromState"`
	ToState   int    `json:"toState"`
	// Mode: road, rail, air, ship or nonmotor (cart, head-load, cycle).
	Mode string `json:"mode"`
	// Purpose: supply, jobwork (sent by a principal to a job worker) or other.
	Purpose string `json:"purpose"`
	// Weighbridge: the trip is only to a weighbridge and back.
	Weighbridge   bool `json:"weighbridge"`
	WeighbridgeKm int  `json:"weighbridgeKm"`
	// NotifiedArea: the user's answer to whether the State has notified this
	// movement's area under its own Rule 138(14)(d): "", yes, no, unsure.
	NotifiedArea string `json:"notifiedArea"`
	Lines        []Line `json:"lines"`
}

// Line is one line of the invoice, bill of supply or challan.
type Line struct {
	EntryKey string `json:"entryKey"` // "" = not in this tool's list
	Goods    string `json:"goods"`
	HSN      string `json:"hsn"`
	// Matches: do the goods, in the state they are in now, fit the entry's
	// words exactly (fresh, unroasted, seed quality ...)? yes, no, unsure.
	Matches string `json:"matches"`
	// Prepacked: are they pre-packed for retail sale in a pack that must
	// carry Legal Metrology declarations? yes, no, unsure.
	Prepacked string `json:"prepacked"`
	PackQty   string `json:"packQty"`  // net quantity in one pack
	PackUnit  string `json:"packUnit"` // kg or l
	// DeoiledCake: only asked when the entry covers de-oiled cake among
	// other goods. yes, no, unsure.
	DeoiledCake string `json:"deoiledCake"`
	Qty         string `json:"qty"`
	Unit        string `json:"unit"`
	TaxableRs   string `json:"taxableRs"`
	RatePct     string `json:"ratePct"`
	CessRs      string `json:"cessRs"`
	// OldSlabChecked: the user has checked that this HSN still carries 12%
	// or 28% on this date.
	OldSlabChecked bool `json:"oldSlabChecked"`
}

// Outcomes.
const (
	Needed        = "needed"
	NotNeeded     = "not_needed"
	TreatAsNeeded = "treat_as_needed"
)

// LineResult is how one line was read.
type LineResult struct {
	N     int    `json:"n"`
	Goods string `json:"goods"`
	// Status: exempt (from GST under the entry), taxable, or open (not
	// settled: unanswered, not in the list, or an unconfirmed entry).
	Status string `json:"status"`
	// Covered: an exempt line Rule 138(14)(e) excuses from the e-way bill.
	Covered bool     `json:"covered"`
	Reasons []string `json:"reasons"`
	// Entry is a copy of the list entry as it stood when this was decided.
	Entry    *Entry   `json:"entry,omitempty"`
	Taxable  Paise    `json:"taxable"`
	CGST     Paise    `json:"cgst"`
	SGST     Paise    `json:"sgst"`
	IGST     Paise    `json:"igst"`
	Cess     Paise    `json:"cess"`
	Value    Paise    `json:"value"`
	Rate     Rate     `json:"rate"`
	Counted  bool     `json:"counted"`
	Warnings []string `json:"warnings"`
}

// Verdict is the answer, with the rule it came from.
type Verdict struct {
	Outcome  string   `json:"outcome"`
	Headline string   `json:"headline"`
	Basis    []string `json:"basis"`   // the rules the answer rests on
	Why      []string `json:"why"`     // the steps, in order
	Caveats  []string `json:"caveats"` // what the answer rests on that the tool could not check
	// Open lists what, once settled, could change the answer.
	Open  []string     `json:"open"`
	Lines []LineResult `json:"lines"`
	// Value is the consignment value tested, open lines counted as taxable.
	Value          Paise  `json:"value"`
	ExcludedExempt Paise  `json:"excludedExempt"`
	Threshold      Paise  `json:"threshold"`
	ThresholdBasis string `json:"thresholdBasis"`
	InterState     bool   `json:"interState"`
	Carry          string `json:"carry"`
	Params         Params `json:"params"`
	Date           string `json:"date"`
}

var (
	modes    = []string{"road", "rail", "air", "ship", "nonmotor"}
	purposes = []string{"supply", "jobwork", "other"}
	answers  = []string{"", "yes", "no", "unsure"}
	// Rates in use from 22 September 2025 (Notification 9/2025-CT(Rate)) and
	// before it. 12% and 28% stayed on a few listed goods after that date, so
	// they are allowed only when the user says they checked.
	ratesFrom2025 = []Rate{0, 250, 1500, 3000, 5000, 18000, 40000}
	ratesBefore   = []Rate{0, 250, 3000, 5000, 12000, 18000, 28000}
)

const maxLines = 50

// Decide reads a movement against the exemption list, the State limits and
// the figures in p. It refuses input it cannot read rather than guessing.
func Decide(m Movement, entries map[string]Entry, limits map[int]StateLimit, p Params) (Verdict, error) {
	if err := p.Validate(); err != nil {
		return Verdict{}, err
	}
	if _, err := ParseDay(m.Date); err != nil {
		return Verdict{}, fmt.Errorf("date of movement: %w", err)
	}
	for _, st := range []int{m.FromState, m.ToState} {
		if _, ok := States[st]; !ok {
			return Verdict{}, fmt.Errorf("choose the State the goods leave from and the State they go to (got %d)", st)
		}
	}
	if !slices.Contains(modes, m.Mode) {
		return Verdict{}, fmt.Errorf("mode of transport %q is not one of road, rail, air, ship, non-motorised", m.Mode)
	}
	if !slices.Contains(purposes, m.Purpose) {
		return Verdict{}, fmt.Errorf("purpose %q is not supply, job work or other", m.Purpose)
	}
	if !slices.Contains(answers, m.NotifiedArea) {
		return Verdict{}, fmt.Errorf("answer %q about a State-notified area is not yes, no or not sure", m.NotifiedArea)
	}
	if m.Weighbridge && (m.WeighbridgeKm < 1 || m.WeighbridgeKm > 10000) {
		return Verdict{}, errors.New("give the distance to the weighbridge in whole kilometres, rounded up: 20.5 km is 21")
	}
	if len(m.Lines) == 0 {
		return Verdict{}, errors.New("add at least one line of goods")
	}
	if len(m.Lines) > maxLines {
		return Verdict{}, fmt.Errorf("at most %d lines in one check", maxLines)
	}

	v := Verdict{Params: p, Date: m.Date, InterState: m.FromState != m.ToState,
		Basis: []string{}, Why: []string{}, Caveats: []string{}, Open: []string{}}
	for i, l := range m.Lines {
		r, err := readLine(i+1, l, m, entries, p)
		if err != nil {
			return Verdict{}, fmt.Errorf("line %d: %w", i+1, err)
		}
		v.Lines = append(v.Lines, r)
	}

	// Threshold: Rule 138(1) between States; a State's own limit inside it.
	v.Threshold, v.ThresholdBasis = p.ThresholdPaise, "Rule 138(1), CGST Rules 2017: consignment value exceeding ₹"+rupeesShort(p.ThresholdPaise)
	if !v.InterState {
		if sl, ok := limits[m.FromState]; ok {
			v.Threshold = sl.LimitPaise
			v.ThresholdBasis = fmt.Sprintf("%s's own limit for movement inside the State, ₹%s, as you entered it (%s)", States[m.FromState], rupeesShort(sl.LimitPaise), sl.Source)
		} else {
			v.Caveats = append(v.Caveats, fmt.Sprintf("Movement inside %s: States may set their own value limit for movement inside the State. No limit for %s is set in this tool, so the Rule 138(1) figure of ₹%s is used. Check your State's rule and set it under Settings.", States[m.FromState], States[m.FromState], rupeesShort(p.ThresholdPaise)))
		}
	}

	// Scenarios bound every way the open lines could be settled (see README):
	// s1 open → taxable, s2 open → exempt and excused, s3 open → exempt but
	// not excused. s1 and s3 give the largest value any settlement can give.
	jobwork := m.Purpose == "jobwork" && v.InterState
	s1, s2, s3 := v.scenario("taxable"), v.scenario("covered"), v.scenario("uncovered")
	need := func(s scen) bool { return !s.allCovered && (jobwork || s.value > v.Threshold) }
	v.Value, v.ExcludedExempt = s1.value, s1.excluded
	for _, r := range v.Lines {
		if r.Status == "open" || openCake(r) {
			v.Open = append(v.Open, fmt.Sprintf("line %d (%s): %s", r.N, nameOf(r), r.Reasons[len(r.Reasons)-1]))
		}
	}
	for i := range v.Lines {
		v.Lines[i].Counted = s1.counted[i]
	}

	// Rule 138(14) clauses that hold whatever the goods are.
	switch {
	case m.Mode == "nonmotor":
		v.Outcome, v.Headline = NotNeeded, "No e-way bill needed: the goods move by a non-motorised conveyance."
		v.Basis = append(v.Basis, "Rule 138(14)(b), CGST Rules 2017: \"where the goods are being transported by a Non-motorised conveyance\"")
		v.Open = []string{}
	case m.Weighbridge && m.WeighbridgeKm <= p.WeighbridgeKm:
		v.Outcome, v.Headline = NotNeeded, fmt.Sprintf("No e-way bill needed: a trip of %d km to a weighbridge and back, within %d km.", m.WeighbridgeKm, p.WeighbridgeKm)
		v.Basis = append(v.Basis, fmt.Sprintf("Rule 138(14)(n), CGST Rules 2017: goods transported up to %d km from the consignor's place of business to a weighbridge for weighment, or back, accompanied by a delivery challan under Rule 55", p.WeighbridgeKm))
		v.Carry = "Carry a delivery challan issued under Rule 55: clause (n) applies only with one."
		v.Open = []string{}
	case m.NotifiedArea == "yes":
		v.Outcome, v.Headline = NotNeeded, "No e-way bill needed, on your answer that your State has notified this area under its own Rule 138(14)(d)."
		v.Basis = append(v.Basis, "Rule 138(14)(d), CGST Rules 2017: movement within areas notified under clause (d) of sub-rule (14) of rule 138 of the State's GST Rules")
		v.Caveats = append(v.Caveats, "This rests only on your answer. The tool holds no State's notified areas; keep a copy of the State notification with the goods.")
		v.Open = []string{}
	}
	if v.Outcome != "" {
		v.Why = append(v.Why, "A clause of Rule 138(14) applies to the whole movement, so the goods and their value were not needed for the answer.")
		if m.Weighbridge && m.WeighbridgeKm > p.WeighbridgeKm {
			v.Why = append(v.Why, "The weighbridge trip is longer than the clause (n) limit, so clause (n) was not used.")
		}
		return v, nil
	}
	if m.Weighbridge {
		v.Why = append(v.Why, fmt.Sprintf("The weighbridge trip of %d km is more than the %d km of Rule 138(14)(n), so that clause does not apply.", m.WeighbridgeKm, p.WeighbridgeKm))
	}
	if m.NotifiedArea == "unsure" {
		v.Caveats = append(v.Caveats, "You were not sure whether your State has notified this area under its Rule 138(14)(d). If it has, no e-way bill is needed; the tool holds no State notifications.")
	}

	n1, n2, n3 := need(s1), need(s2), need(s3)
	switch {
	case !n1 && !n2 && !n3:
		v.Outcome = NotNeeded
	case n1 && n2 && n3:
		v.Outcome = Needed
	default:
		v.Outcome = TreatAsNeeded
	}

	switch {
	case v.Outcome == NotNeeded && s1.allCovered:
		v.Headline = "No e-way bill needed: every line is exempt goods that Rule 138(14)(e) excuses."
		v.Basis = append(v.Basis, "Rule 138(14)(e), CGST Rules 2017: goods, other than de-oiled cake, specified in the Schedule of the GST exemption notification (Notification 2/2017-CT(Rate) in the rule's text; replaced by Notification 10/2025-CT(Rate) from 22 September 2025)")
		v.Caveats = append(v.Caveats, "Rule 138(14)(e) on the CBIC site still names Notification 2/2017, which Notification 10/2025 replaced on 22 September 2025. Reading it as 10/2025 is the reasonable reading; no official source checked here confirms it.")
		v.Carry = "Carry the bill of supply or delivery challan with the goods (Rule 138A(1)(a))."
	case v.Outcome == NotNeeded:
		v.Headline = fmt.Sprintf("No e-way bill needed: the consignment value of ₹%s does not exceed ₹%s.", inr(v.Value), inr(v.Threshold))
		v.Basis = append(v.Basis, v.ThresholdBasis)
		if v.Value > 0 && v.Value == v.Threshold {
			v.Why = append(v.Why, "The value is exactly at the limit. The rule needs a bill only for a value exceeding it, so none is needed; one paisa more and it would be.")
		}
		v.Why = append(v.Why, "You may still generate one voluntarily (Rule 138(3), first proviso).")
		v.Carry = "Carry the invoice, bill of supply or delivery challan with the goods (Rule 138A(1)(a))."
	default:
		if jobwork {
			v.Basis = append(v.Basis, "Rule 138(1), proviso: goods sent by a principal in one State to a job worker in another State need an e-way bill irrespective of the value")
		}
		if v.Value > v.Threshold || s3.value > v.Threshold || !jobwork {
			v.Basis = append(v.Basis, v.ThresholdBasis)
		}
		if v.Outcome == Needed {
			if jobwork && v.Value <= v.Threshold {
				v.Headline = "E-way bill needed: goods sent to a job worker in another State need one whatever the value."
			} else {
				v.Headline = fmt.Sprintf("E-way bill needed: the consignment value of ₹%s exceeds ₹%s and the goods are not all excused.", inr(v.Value), inr(v.Threshold))
			}
		} else {
			v.Headline = "Treat an e-way bill as needed: part of the answer is not settled, and settled one way it needs a bill."
		}
		v.Carry = "Generate the e-way bill before the goods move, and carry it with the invoice, bill of supply or challan (Rule 138A(1))."
	}

	if v.ExcludedExempt > 0 {
		v.Why = append(v.Why, fmt.Sprintf("₹%s of exempt goods on the same document is left out of the value: Explanation 2 to Rule 138(1) excludes exempt supply where one invoice carries both exempt and taxable goods.", inr(v.ExcludedExempt)))
	}
	if s3.value != s1.value && n3 != n1 {
		v.Why = append(v.Why, fmt.Sprintf("If the open lines turn out exempt, no taxable line is left beside the line not excused, so the whole document value of ₹%s would count.", inr(s3.value)))
	}
	if v.Outcome == TreatAsNeeded {
		v.Why = append(v.Why, "Open lines are counted as taxable until settled. Settle each open line below and check again.")
	}
	if v.Outcome != TreatAsNeeded {
		v.Open = []string{} // a settled answer has nothing left that could change it
	}
	for _, r := range v.Lines {
		if r.Entry != nil && r.Status != "open" && !r.Entry.Confirmed {
			v.Caveats = append(v.Caveats, fmt.Sprintf("Line %d was read against %s, which you have not yet confirmed against the notification.", r.N, r.Entry.Cite()))
		}
	}
	return v, nil
}

type scen struct {
	allCovered bool
	value      Paise
	excluded   Paise
	counted    []bool
}

// scenario works the value test with every open line settled as how says.
func (v Verdict) scenario(how string) scen {
	type st struct {
		exempt, covered bool
	}
	states := make([]st, len(v.Lines))
	anyTaxable := false
	for i, r := range v.Lines {
		switch {
		case r.Status == "exempt" && openCake(r):
			states[i] = st{true, how == "covered"}
		case r.Status == "exempt":
			states[i] = st{true, r.Covered}
		case r.Status == "taxable":
			states[i] = st{false, false}
		default: // open
			states[i] = st{how != "taxable", how == "covered"}
		}
		if !states[i].exempt {
			anyTaxable = true
		}
	}
	s := scen{allCovered: true, counted: make([]bool, len(v.Lines))}
	for i, r := range v.Lines {
		if !states[i].covered {
			s.allCovered = false
		}
		if anyTaxable && states[i].exempt {
			s.excluded += r.Value
			continue
		}
		s.value += r.Value
		s.counted[i] = true
	}
	return s
}

// openCake: an exempt line whose de-oiled cake question is unanswered or
// unsettled, so whether Rule 138(14)(e) excuses it is open.
func openCake(r LineResult) bool {
	return r.Entry != nil && r.Status == "exempt" && !r.Covered && r.cakeOpen()
}

func (r LineResult) cakeOpen() bool {
	for _, w := range r.Reasons {
		if strings.HasPrefix(w, cakeOpenPrefix) {
			return true
		}
	}
	return false
}

const cakeOpenPrefix = "Not settled whether this is de-oiled cake"

func nameOf(r LineResult) string {
	if strings.TrimSpace(r.Goods) != "" {
		return r.Goods
	}
	if r.Entry != nil {
		return "S.No. " + r.Entry.Serial
	}
	return "goods"
}

func readLine(n int, l Line, m Movement, entries map[string]Entry, p Params) (LineResult, error) {
	r := LineResult{N: n, Goods: strings.TrimSpace(l.Goods), Reasons: []string{}, Warnings: []string{}}
	for _, a := range []string{l.Matches, l.Prepacked, l.DeoiledCake} {
		if !slices.Contains(answers, a) {
			return r, fmt.Errorf("answer %q is not yes, no or not sure", a)
		}
	}
	var err error
	if strings.TrimSpace(l.TaxableRs) == "" {
		return r, errors.New("give the taxable value from the invoice, bill of supply or challan")
	}
	if r.Taxable, err = ParsePaise(l.TaxableRs); err != nil {
		return r, fmt.Errorf("taxable value: %w", err)
	}
	if r.Cess, err = ParsePaise(l.CessRs); err != nil {
		return r, fmt.Errorf("cess: %w", err)
	}
	if r.Rate, err = ParseRate(l.RatePct); err != nil {
		return r, fmt.Errorf("GST rate: %w", err)
	}
	if err := rateAllowed(r.Rate, m.Date, p, l.OldSlabChecked); err != nil {
		return r, err
	}
	if m.FromState == m.ToState {
		half := r.Rate / 2
		r.CGST, r.SGST = TaxOn(r.Taxable, half), TaxOn(r.Taxable, r.Rate-half)
	} else {
		r.IGST = TaxOn(r.Taxable, r.Rate)
	}
	r.Value = r.Taxable + r.CGST + r.SGST + r.IGST + r.Cess

	key := strings.TrimSpace(l.EntryKey)
	if key == "" {
		r.Status = "open"
		r.Reasons = append(r.Reasons, "These goods are not matched to an entry in this tool's exemption list. Not in this tool's data is not the same as taxable: find the goods in Notification 10/2025, add the entry under Exemption list, and check again. Until then they are counted as taxable.")
		return r, nil
	}
	e, ok := entries[key]
	if !ok {
		return r, fmt.Errorf("entry %q is not in the exemption list; reload the page", key)
	}
	snap := e
	r.Entry = &snap
	switch {
	case !e.InForce(m.Date) && m.Date < p.ListFrom:
		r.Status = "open"
		r.Reasons = append(r.Reasons, fmt.Sprintf("The movement date is before %s. Before then the exemption list was Notification 2/2017-CT(Rate), which this tool does not hold.", p.ListFrom))
		return r, nil
	case !e.InForce(m.Date):
		r.Status = "open"
		to := "open-ended"
		if e.To != "" {
			to = e.To
		}
		r.Reasons = append(r.Reasons, fmt.Sprintf("%s is in force from %s to %s, not on %s.", e.Cite(), e.From, to, m.Date))
		return r, nil
	}
	switch l.Matches {
	case "no":
		r.Status = "open"
		r.Reasons = append(r.Reasons, fmt.Sprintf("You said the goods, as they are now, do not fit the words of %s. Choose the entry that fits; if none does, the goods are taxable.", e.Cite()))
		return r, nil
	case "yes":
		r.Reasons = append(r.Reasons, fmt.Sprintf("You confirmed the goods fit the words of %s.", e.Cite()))
	default:
		r.Status = "open"
		r.Reasons = append(r.Reasons, fmt.Sprintf("Not settled whether the goods, as they are now (fresh or dried, raw or processed, seed quality or not), fit the words of %s.", e.Cite()))
		return r, nil
	}

	if e.PrepackTest {
		switch l.Prepacked {
		case "no":
			r.Reasons = append(r.Reasons, "Not pre-packed for retail sale with Legal Metrology declarations, so not \"pre-packaged and labelled\": the entry applies.")
		case "yes":
			if l.PackUnit != "kg" && l.PackUnit != "l" {
				r.Status = "open"
				r.Reasons = append(r.Reasons, "Not settled: give the net quantity of one pack in kg or litres.")
				return r, nil
			}
			q, err := ParseMilli(l.PackQty)
			if err != nil || q == 0 {
				r.Status = "open"
				why := ""
				if err != nil && strings.TrimSpace(l.PackQty) != "" {
					why = " (" + err.Error() + ")"
				}
				r.Reasons = append(r.Reasons, "Not settled: give the net quantity of one pack, so the 25 kg / 25 litre test can be applied"+why+".")
				return r, nil
			}
			unit := map[string]string{"kg": "kg", "l": "litre"}[l.PackUnit]
			if q <= p.PackLimitMilli {
				r.Status = "taxable"
				r.Reasons = append(r.Reasons, fmt.Sprintf("Pre-packed for retail sale in packs of %s %s, which is not more than %s %s: \"pre-packaged and labelled\" (Explanation (ii) to the Schedule), so %s does not exempt them.", l.PackQty, unit, milli(p.PackLimitMilli), unit, e.Cite()))
				if r.Rate == 0 {
					r.Warnings = append(r.Warnings, "The GST rate on this line is 0%, but pre-packaged and labelled goods are outside the exemption. Check the rate on the invoice.")
				}
				return r, nil
			}
			r.Reasons = append(r.Reasons, fmt.Sprintf("Packs of %s %s are more than %s %s, so they are not \"pre-packaged and labelled\" as the Schedule defines it, even with a label: the entry applies.", l.PackQty, unit, milli(p.PackLimitMilli), unit))
		default:
			r.Status = "open"
			r.Reasons = append(r.Reasons, "Not settled whether the goods are pre-packed for retail sale in packs that must carry Legal Metrology declarations. The test is the pack, not the brand.")
			return r, nil
		}
	}

	r.Status = "exempt"
	if r.Rate > 0 {
		r.Warnings = append(r.Warnings, fmt.Sprintf("This line is read as exempt, but it carries %s%% GST. Either the rate or the answers above are wrong.", r.Rate))
	}
	switch {
	case e.DeoiledCake == "unclear":
		r.Reasons = append(r.Reasons, cakeOpenPrefix+": Rule 138(14)(e) excludes de-oiled cake, and whether these goods count as de-oiled cake is not settled in this tool, so they are not treated as excused.")
		r.Covered = false
	case e.DeoiledCake == "ask" && l.DeoiledCake == "yes":
		r.Reasons = append(r.Reasons, "De-oiled cake: exempt from GST under the entry, but Rule 138(14)(e) does not excuse it from the e-way bill.")
		r.Covered = false
	case e.DeoiledCake == "ask" && l.DeoiledCake != "no":
		r.Reasons = append(r.Reasons, cakeOpenPrefix+": this entry covers de-oiled cake among other feeds, and Rule 138(14)(e) does not excuse de-oiled cake.")
		r.Covered = false
	default:
		r.Covered = true
	}
	if !e.Confirmed {
		r.Status = "open"
		r.Reasons = append(r.Reasons, fmt.Sprintf("Not settled: %s has not been confirmed against the notification itself (Exemption list tab). Until it is, the line is counted as taxable.", e.Cite()))
	}
	return r, nil
}

func rateAllowed(r Rate, date string, p Params, checked bool) error {
	if date < p.ListFrom {
		if !slices.Contains(ratesBefore, r) {
			return fmt.Errorf("%s%% is not a GST rate this tool knows for a date before %s", r, p.ListFrom)
		}
		return nil
	}
	if slices.Contains(ratesFrom2025, r) {
		return nil
	}
	if (r == 12000 || r == 28000) && checked {
		return nil
	}
	if r == 12000 || r == 28000 {
		return fmt.Errorf("%s%% ended for most goods on 22 September 2025; tick the box only if you have checked this HSN still carries it on %s", r, date)
	}
	return fmt.Errorf("%s%% is not a GST rate this tool knows (0, 0.25, 1.5, 3, 5, 18 or 40)", r)
}

func milli(q int64) string {
	if q%1000 == 0 {
		return fmt.Sprintf("%d", q/1000)
	}
	return strings.TrimRight(fmt.Sprintf("%d.%03d", q/1000, q%1000), "0")
}

// rupeesShort is ₹50,000 written as 50,000 (whole rupees with Indian
// grouping), or with paise when there are any.
func rupeesShort(p Paise) string {
	whole := int64(p / 100)
	s := fmt.Sprintf("%d", whole)
	if len(s) > 3 {
		head, tail := s[:len(s)-3], s[len(s)-3:]
		var parts []string
		for len(head) > 2 {
			parts = append([]string{head[len(head)-2:]}, parts...)
			head = head[:len(head)-2]
		}
		if head != "" {
			parts = append([]string{head}, parts...)
		}
		s = strings.Join(parts, ",") + "," + tail
	}
	if p%100 != 0 {
		s += fmt.Sprintf(".%02d", p%100)
	}
	return s
}

// inr is an amount with Indian digit grouping and paise: 1,20,000.00.
func inr(p Paise) string { return fmt.Sprintf("%s.%02d", rupeesShort(p-p%100), p%100) }
