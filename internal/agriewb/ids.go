package agriewb

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// URP is how the e-way bill system writes an unregistered person in place of
// a GSTIN.
const URP = "URP"

const gstinChars = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"

// GSTINChecksumOK reports whether the fifteenth character of a GSTIN is the
// check character computed from the first fourteen (the mod-36 scheme).
func GSTINChecksumOK(gstin string) bool {
	if len(gstin) != 15 {
		return false
	}
	sum := 0
	for i := 0; i < 14; i++ {
		v := strings.IndexByte(gstinChars, gstin[i])
		if v < 0 {
			return false
		}
		factor := 1
		if i%2 == 1 {
			factor = 2
		}
		p := v * factor
		sum += p/36 + p%36
	}
	return gstin[14] == gstinChars[(36-sum%36)%36]
}

// NormaliseID upper-cases and strips spaces, dashes and dots from a GSTIN,
// transporter ID or vehicle number as typed.
func NormaliseID(raw string) string {
	r := strings.NewReplacer(" ", "", "-", "", ".", "")
	return strings.ToUpper(r.Replace(strings.TrimSpace(raw)))
}

// CheckGSTIN validates a GSTIN and returns its State code. URP is accepted
// and returns 0, because an unregistered party has no GSTIN State.
func CheckGSTIN(raw string) (int, error) {
	g := NormaliseID(raw)
	if g == URP {
		return 0, nil
	}
	if len(g) != 15 {
		return 0, fmt.Errorf("GSTIN %q is not 15 characters", raw)
	}
	if g[0] < '0' || g[0] > '9' || g[1] < '0' || g[1] > '9' {
		return 0, fmt.Errorf("GSTIN %q does not start with a two-digit State code", raw)
	}
	state := int(g[0]-'0')*10 + int(g[1]-'0')
	if _, ok := States[state]; !ok || state == 99 {
		return 0, fmt.Errorf("GSTIN %q starts with %02d, which is not a State code", raw, state)
	}
	if !GSTINChecksumOK(g) {
		return 0, fmt.Errorf("GSTIN %q fails its check character: a character is mistyped", raw)
	}
	return state, nil
}

// States maps the GST State codes used on e-way bills to their names.
var States = map[int]string{
	1: "Jammu and Kashmir", 2: "Himachal Pradesh", 3: "Punjab", 4: "Chandigarh",
	5: "Uttarakhand", 6: "Haryana", 7: "Delhi", 8: "Rajasthan", 9: "Uttar Pradesh",
	10: "Bihar", 11: "Sikkim", 12: "Arunachal Pradesh", 13: "Nagaland", 14: "Manipur",
	15: "Mizoram", 16: "Tripura", 17: "Meghalaya", 18: "Assam", 19: "West Bengal",
	20: "Jharkhand", 21: "Odisha", 22: "Chhattisgarh", 23: "Madhya Pradesh",
	24: "Gujarat", 26: "Dadra and Nagar Haveli and Daman and Diu", 27: "Maharashtra",
	29: "Karnataka", 30: "Goa", 31: "Lakshadweep", 32: "Kerala", 33: "Tamil Nadu",
	34: "Puducherry", 35: "Andaman and Nicobar Islands", 36: "Telangana",
	37: "Andhra Pradesh", 38: "Ladakh", 97: "Other Territory",
}

var (
	pinRE    = regexp.MustCompile(`^[1-9][0-9]{5}$`)
	hsnRE    = regexp.MustCompile(`^[0-9]{4}([0-9]{2}){0,2}$`)
	docNoRE  = regexp.MustCompile(`^[A-Za-z0-9/-]{1,16}$`)
	digitsRE = regexp.MustCompile(`^[0-9]+$`)
)

// EWBNoLengths are the digit counts an e-way bill number may have: twelve up
// to 31 December 2026, fourteen announced from 1 January 2027. Both are kept
// valid whatever the date, because a twelve-digit bill can still be running.
// The number is always stored as text.
var EWBNoLengths = []int{12, 14}

// ValidPIN reports whether a PIN code has the six-digit Indian shape.
func ValidPIN(pin string) bool { return pinRE.MatchString(strings.TrimSpace(pin)) }

// ValidEWBNo reports whether s is all digits and one of EWBNoLengths long.
func ValidEWBNo(s string) bool {
	s = strings.TrimSpace(s)
	return digitsRE.MatchString(s) && slices.Contains(EWBNoLengths, len(s))
}

// HSNDigits strips spaces from an HSN as printed in the notification
// ("1211 90 13") and reports whether what is left is 4, 6 or 8 digits.
func HSNDigits(raw string) (string, bool) {
	s := strings.ReplaceAll(strings.TrimSpace(raw), " ", "")
	return s, hsnRE.MatchString(s)
}
