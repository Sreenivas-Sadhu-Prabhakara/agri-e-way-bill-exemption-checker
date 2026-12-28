// Package agriewb holds the pure logic of the agri e-way bill exemption
// checker: reading a consignment of farm goods against Rule 138 of the CGST
// Rules and the exemption list of Notification 10/2025-Central Tax (Rate),
// giving a verdict that names the clause it came from, and shaping the
// request body an e-way bill API client sends when a bill is needed. Nothing
// here touches the network or the disk.
//
// The money and rate types are adapted from the Open MSME e-way bill bulk
// generator (MSME-147), whose arithmetic is already tested there.
package agriewb

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// groupedRE is a whole number with well-formed thousands separators: Indian
// (1,00,000) or international (100,000) grouping.
var groupedRE = regexp.MustCompile(`^(\d{1,3}(,\d{3})+|\d{1,2}(,\d{2})*,\d{3})$`)

// splitNumber cuts a number at its decimal point and takes the thousands
// separators out of the whole part. A comma anywhere else is refused, so a
// decimal comma ("24,5") is never read as 245.
func splitNumber(raw, s string) (whole, frac string, hasDot bool, err error) {
	whole, frac, hasDot = strings.Cut(s, ".")
	if strings.Contains(frac, ",") || (strings.Contains(whole, ",") && !groupedRE.MatchString(whole)) {
		return "", "", false, fmt.Errorf("%q: a comma can only separate thousands, as in 1,00,000 or 100,000; for a decimal, type a point, as in 24.5", raw)
	}
	return strings.ReplaceAll(whole, ",", ""), frac, hasDot, nil
}

// Paise is money in paise. Every amount is an integer count of paise so that
// totals and tax never pick up binary floating-point error.
type Paise int64

// ParsePaise reads a rupee amount such as "1,23,456.7" or "₹ 500" into paise.
// More than two decimal places is refused rather than rounded.
func ParsePaise(raw string) (Paise, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "₹")
	s = strings.TrimPrefix(s, "Rs.")
	s = strings.TrimPrefix(s, "Rs")
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("%q is negative; an invoice value cannot be", raw)
	}
	whole, frac, hasDot, err := splitNumber(raw, s)
	if err != nil {
		return 0, err
	}
	if whole == "" {
		whole = "0"
	}
	if hasDot && (len(frac) == 0 || len(frac) > 2) {
		return 0, fmt.Errorf("%q is not an amount in rupees and paise", raw)
	}
	for len(frac) < 2 {
		frac += "0"
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || w > 1e13 {
		return 0, fmt.Errorf("%q is not an amount in rupees", raw)
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not an amount in rupees and paise", raw)
	}
	return Paise(w*100 + f), nil
}

// Rupees formats paise as a plain decimal with two places, "12345.60".
func (p Paise) Rupees() string {
	sign := ""
	if p < 0 {
		sign, p = "-", -p
	}
	return fmt.Sprintf("%s%d.%02d", sign, p/100, p%100)
}

// Number is the amount as a JSON number with exactly two decimals.
func (p Paise) Number() json.Number { return json.Number(p.Rupees()) }

// Rate is a tax rate in thousandths of a per cent: 18% is 18000, 0.25% is 250.
// Integer, so halving a GST rate into its CGST and SGST shares is exact.
type Rate int64

// ParseRate reads "18", "18%" or "0.25" into a Rate.
func ParseRate(raw string) (Rate, error) {
	s := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(raw), "%"))
	if s == "" {
		return 0, nil
	}
	whole, frac, hasDot := strings.Cut(s, ".")
	if whole == "" {
		whole = "0"
	}
	if hasDot && (len(frac) == 0 || len(frac) > 3) {
		return 0, fmt.Errorf("%q is not a rate this tool can hold exactly", raw)
	}
	for len(frac) < 3 {
		frac += "0"
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || w < 0 || w > 100 {
		return 0, fmt.Errorf("%q is not a percentage between 0 and 100", raw)
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil || f < 0 {
		return 0, fmt.Errorf("%q is not a percentage", raw)
	}
	r := Rate(w*1000 + f)
	if r > 100000 {
		return 0, fmt.Errorf("%q is more than 100 per cent", raw)
	}
	return r, nil
}

// String formats the rate without trailing zeros: "18", "0.25", "1.5".
func (r Rate) String() string {
	s := fmt.Sprintf("%d.%03d", r/1000, r%1000)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}

// Number is the rate as a JSON number.
func (r Rate) Number() json.Number { return json.Number(r.String()) }

// TaxOn is the tax at rate r on base, rounded half up to the nearest paisa.
func TaxOn(base Paise, r Rate) Paise {
	if base <= 0 || r <= 0 {
		return 0
	}
	n := int64(base) * int64(r)
	return Paise((n + 50000) / 100000)
}

// ParseMilli reads a quantity such as "25", "24.5" or "0.250" into
// thousandths (grams for kilograms, millilitres for litres). More than three
// decimal places is refused rather than rounded, so a pack of 25.0004 kg is
// never quietly read as 25 kg.
func ParseMilli(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("no quantity given")
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("%q is negative", raw)
	}
	whole, frac, hasDot, err := splitNumber(raw, s)
	if err != nil {
		return 0, err
	}
	if whole == "" {
		whole = "0"
	}
	if hasDot && (len(frac) == 0 || len(frac) > 3) {
		return 0, fmt.Errorf("%q has more than three decimal places", raw)
	}
	for len(frac) < 3 {
		frac += "0"
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || w > 1e9 {
		return 0, fmt.Errorf("%q is not a quantity", raw)
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not a quantity", raw)
	}
	return w*1000 + f, nil
}
