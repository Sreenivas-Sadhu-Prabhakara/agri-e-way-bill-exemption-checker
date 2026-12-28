package agriewb

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// This is the only file that knows the NIC e-way bill API "generate"
// request layout. The field names follow the NIC e-way bill API as the Open
// MSME e-way bill bulk generator (MSME-147) uses them; neither tool was
// checked against the current NIC schema, and this tool never sends the
// request. An API client (your GSP's, or your own registered one) signs,
// encrypts and submits it with your credentials, or you key the same
// details into the portal by hand.

// GenItem is one line of itemList in a generate request.
type GenItem struct {
	ProductName   string      `json:"productName"`
	ProductDesc   string      `json:"productDesc"`
	HsnCode       json.Number `json:"hsnCode"`
	Quantity      json.Number `json:"quantity"`
	QtyUnit       string      `json:"qtyUnit"`
	CgstRate      json.Number `json:"cgstRate"`
	SgstRate      json.Number `json:"sgstRate"`
	IgstRate      json.Number `json:"igstRate"`
	CessRate      json.Number `json:"cessRate"`
	TaxableAmount json.Number `json:"taxableAmount"`
}

// GenRequest is the body of a generate e-way bill request.
type GenRequest struct {
	SupplyType       string      `json:"supplyType"`
	SubSupplyType    string      `json:"subSupplyType"`
	SubSupplyDesc    string      `json:"subSupplyDesc"`
	DocType          string      `json:"docType"`
	DocNo            string      `json:"docNo"`
	DocDate          string      `json:"docDate"`
	FromGstin        string      `json:"fromGstin"`
	FromTrdName      string      `json:"fromTrdName"`
	FromAddr1        string      `json:"fromAddr1"`
	FromAddr2        string      `json:"fromAddr2"`
	FromPlace        string      `json:"fromPlace"`
	FromPincode      json.Number `json:"fromPincode"`
	ActFromStateCode int         `json:"actFromStateCode"`
	FromStateCode    int         `json:"fromStateCode"`
	ToGstin          string      `json:"toGstin"`
	ToTrdName        string      `json:"toTrdName"`
	ToAddr1          string      `json:"toAddr1"`
	ToAddr2          string      `json:"toAddr2"`
	ToPlace          string      `json:"toPlace"`
	ToPincode        json.Number `json:"toPincode"`
	ActToStateCode   int         `json:"actToStateCode"`
	ToStateCode      int         `json:"toStateCode"`
	TransactionType  int         `json:"transactionType"`
	OtherValue       json.Number `json:"otherValue"`
	TotalValue       json.Number `json:"totalValue"`
	CgstValue        json.Number `json:"cgstValue"`
	SgstValue        json.Number `json:"sgstValue"`
	IgstValue        json.Number `json:"igstValue"`
	CessValue        json.Number `json:"cessValue"`
	TotInvValue      json.Number `json:"totInvValue"`
	TransporterID    string      `json:"transporterId"`
	TransporterName  string      `json:"transporterName"`
	TransDocNo       string      `json:"transDocNo"`
	TransMode        string      `json:"transMode"`
	TransDistance    string      `json:"transDistance"`
	TransDocDate     string      `json:"transDocDate"`
	VehicleNo        string      `json:"vehicleNo"`
	VehicleType      string      `json:"vehicleType"`
	ItemList         []GenItem   `json:"itemList"`
}

// Code lists: the values the NIC e-way bill system uses for these fields.
var (
	SubSupplyTypes = map[int]string{1: "Supply", 4: "Job Work", 5: "For Own Use", 8: "Others"}
	DocTypes       = map[string]string{"INV": "Tax Invoice", "BIL": "Bill of Supply", "CHL": "Delivery Challan", "OTH": "Others"}
	TransModes     = map[string]string{"road": "1", "rail": "2", "air": "3", "ship": "4"}
	// QtyUnits is a short list of the unit codes (UQC) farm goods use.
	QtyUnits = []string{"KGS", "QTL", "TON", "LTR", "NOS", "BAG", "OTH"}
)

// Party is the consignor or consignee.
type Party struct {
	GSTIN string `json:"gstin"`
	Name  string `json:"name"`
	Addr1 string `json:"addr1"`
	Addr2 string `json:"addr2"`
	Place string `json:"place"`
	PIN   string `json:"pin"`
}

// PartA is what the bill needs beyond the check: parties, document,
// transport. Transaction type is always Regular (1): bill-to/ship-to is not
// handled here.
type PartA struct {
	SupplyType      string `json:"supplyType"` // O outward, I inward
	SubSupplyType   int    `json:"subSupplyType"`
	SubSupplyDesc   string `json:"subSupplyDesc"`
	DocType         string `json:"docType"`
	DocNo           string `json:"docNo"`
	DocDate         string `json:"docDate"` // YYYY-MM-DD
	From            Party  `json:"from"`
	To              Party  `json:"to"`
	DistanceKm      int    `json:"distanceKm"`
	TransporterID   string `json:"transporterId"`
	TransporterName string `json:"transporterName"`
	TransDocNo      string `json:"transDocNo"`
	TransDocDate    string `json:"transDocDate"`
	VehicleNo       string `json:"vehicleNo"`
	// Voluntary: the check said no bill is needed and the user wants one
	// anyway (Rule 138(3), first proviso).
	Voluntary bool `json:"voluntary"`
}

// Issue is one finding against the Part A details. An "error" stops the
// request being prepared; a "warn" is shown and left to the user.
type Issue struct {
	Level string `json:"level"`
	Field string `json:"field"`
	Msg   string `json:"msg"`
}

// CheckPartA checks the details against the movement and its verdict. now
// is the moment of the request, so a page left open overnight cannot carry
// yesterday's "today".
func CheckPartA(a PartA, m Movement, v Verdict, now time.Time, p Params) []Issue {
	out := []Issue{}
	add := func(level, field, f string, args ...any) {
		out = append(out, Issue{level, field, fmt.Sprintf(f, args...)})
	}
	if v.Outcome == NotNeeded && !a.Voluntary {
		add("error", "voluntary", "The check says no e-way bill is needed. Tick \"generate one anyway\" if you want one.")
	}
	if _, ok := TransModes[m.Mode]; !ok {
		add("error", "mode", "There is no e-way bill transport mode for a non-motorised conveyance.")
	}
	if a.SupplyType != "O" && a.SupplyType != "I" {
		add("error", "supplyType", "Choose outward or inward.")
	}
	if _, ok := SubSupplyTypes[a.SubSupplyType]; !ok {
		add("error", "subSupplyType", "Choose a sub-supply type.")
	}
	if a.SubSupplyType == 8 && strings.TrimSpace(a.SubSupplyDesc) == "" {
		add("error", "subSupplyDesc", "Sub-supply type Others needs a description.")
	}
	if m.Purpose == "jobwork" && a.SubSupplyType != 4 {
		add("warn", "subSupplyType", "The check was for goods sent to a job worker, but the sub-supply type is not Job Work.")
	}
	if _, ok := DocTypes[a.DocType]; !ok {
		add("error", "docType", "Choose the document type.")
	}
	if !docNoRE.MatchString(strings.TrimSpace(a.DocNo)) {
		add("error", "docNo", "The document number must be 1 to 16 letters, digits, / or -.")
	}
	if d, err := ParseDay(a.DocDate); err != nil {
		add("error", "docDate", "Give the document date.")
	} else {
		today, _ := ParseDay(Today(now))
		switch {
		case d.After(today):
			add("error", "docDate", "The document date %s is after today (%s, India time).", a.DocDate, Today(now))
		case p.MaxDocAgeDays > 0 && today.Sub(d) > time.Duration(p.MaxDocAgeDays)*24*time.Hour:
			add("error", "docDate", "The document is more than %d days old; the portal refuses it.", p.MaxDocAgeDays)
		}
		if m.Date < a.DocDate {
			add("warn", "docDate", "The movement date %s is before the document date %s.", m.Date, a.DocDate)
		}
	}
	allExempt := true
	for _, r := range v.Lines {
		if r.Status != "exempt" {
			allExempt = false
		}
	}
	if a.DocType == "INV" && allExempt {
		add("warn", "docType", "Every line is exempt goods: a bill of supply (BIL), not a tax invoice, is the usual document.")
	}
	for _, side := range []struct {
		name  string
		pt    Party
		state int
	}{{"from", a.From, m.FromState}, {"to", a.To, m.ToState}} {
		st, err := CheckGSTIN(side.pt.GSTIN)
		switch {
		case err != nil:
			add("error", side.name+".gstin", "%s", err.Error())
		case st != 0 && st != side.state:
			add("error", side.name+".gstin", "This GSTIN is registered in %s, but the check said the goods %s %s. Bill-to/ship-to movements are not handled here.", States[st], map[string]string{"from": "leave from", "to": "go to"}[side.name], States[side.state])
		}
		if strings.TrimSpace(side.pt.Name) == "" {
			add("error", side.name+".name", "Give the %s party's name.", side.name)
		}
		if strings.TrimSpace(side.pt.Place) == "" {
			add("error", side.name+".place", "Give the %s place.", side.name)
		}
		if !ValidPIN(side.pt.PIN) {
			add("error", side.name+".pin", "The %s PIN code must be six digits.", side.name)
		}
	}
	if NormaliseID(a.From.GSTIN) == URP && NormaliseID(a.To.GSTIN) == URP {
		add("warn", "from.gstin", "Both parties are unregistered (URP): Rule 138(1) puts the duty on a registered person.")
	}
	if a.DistanceKm < 1 || a.DistanceKm > 4000 {
		add("error", "distanceKm", "Give the approximate distance, 1 to 4,000 km.")
	}
	if strings.TrimSpace(a.VehicleNo) == "" && strings.TrimSpace(a.TransDocNo) == "" {
		add("warn", "vehicleNo", "No vehicle or transport document: this is Part A only. The goods may not move until Part B is filled in (except the 50 km proviso to Rule 138(3)).")
	}
	if a.TransporterID != "" {
		if _, err := CheckGSTIN(a.TransporterID); err != nil && len(NormaliseID(a.TransporterID)) != 15 {
			add("warn", "transporterId", "The transporter ID is usually a 15-character GSTIN or TRANSIN.")
		}
	}
	for i, l := range m.Lines {
		r := v.Lines[i]
		if _, ok := HSNDigits(lineHSN(l, r)); !ok {
			add("error", fmt.Sprintf("lines.%d.hsn", i), "Line %d: give a 4, 6 or 8 digit HSN code (the entry's \"%s\" is not one code).", i+1, entryHSN(r))
		}
		if q, err := ParseMilli(l.Qty); err != nil || q == 0 {
			add("error", fmt.Sprintf("lines.%d.qty", i), "Line %d: give the quantity.", i+1)
		}
		if !slices.Contains(QtyUnits, l.Unit) {
			add("error", fmt.Sprintf("lines.%d.unit", i), "Line %d: choose a unit.", i+1)
		}
	}
	return out
}

func entryHSN(r LineResult) string {
	if r.Entry == nil {
		return ""
	}
	return r.Entry.HSN
}

// lineHSN is the HSN the user typed for the line, or the entry's own when it
// is a single code.
func lineHSN(l Line, r LineResult) string {
	if s := strings.TrimSpace(l.HSN); s != "" {
		return s
	}
	return entryHSN(r)
}

// Blocking reports whether any issue is an error.
func Blocking(issues []Issue) bool {
	for _, i := range issues {
		if i.Level == "error" {
			return true
		}
	}
	return false
}

// BuildRequest shapes a checked movement into a generate request. Call it
// only when CheckPartA found no error.
func BuildRequest(a PartA, m Movement, v Verdict) GenRequest {
	stateOf := func(gstin string, fallback int) int {
		if st, err := CheckGSTIN(gstin); err == nil && st != 0 {
			return st
		}
		return fallback
	}
	vehicle := NormaliseID(a.VehicleNo)
	vehicleType := ""
	if m.Mode == "road" && vehicle != "" {
		vehicleType = "R"
	}
	r := GenRequest{
		SupplyType: a.SupplyType, SubSupplyType: strconv.Itoa(a.SubSupplyType), SubSupplyDesc: a.SubSupplyDesc,
		DocType: a.DocType, DocNo: strings.TrimSpace(a.DocNo), DocDate: portalDate(a.DocDate),
		FromGstin: NormaliseID(a.From.GSTIN), FromTrdName: a.From.Name, FromAddr1: a.From.Addr1, FromAddr2: a.From.Addr2,
		FromPlace: a.From.Place, FromPincode: json.Number(strings.TrimSpace(a.From.PIN)),
		ActFromStateCode: m.FromState, FromStateCode: stateOf(a.From.GSTIN, m.FromState),
		ToGstin: NormaliseID(a.To.GSTIN), ToTrdName: a.To.Name, ToAddr1: a.To.Addr1, ToAddr2: a.To.Addr2,
		ToPlace: a.To.Place, ToPincode: json.Number(strings.TrimSpace(a.To.PIN)),
		ActToStateCode: m.ToState, ToStateCode: stateOf(a.To.GSTIN, m.ToState),
		TransactionType: 1, OtherValue: Paise(0).Number(),
		TransporterID: NormaliseID(a.TransporterID), TransporterName: a.TransporterName,
		TransDocNo: a.TransDocNo, TransMode: TransModes[m.Mode], TransDistance: strconv.Itoa(a.DistanceKm),
		TransDocDate: portalDate(a.TransDocDate), VehicleNo: vehicle, VehicleType: vehicleType,
		ItemList: []GenItem{},
	}
	var taxable, cg, sg, ig, cess, total Paise
	for i, l := range m.Lines {
		lr := v.Lines[i]
		hsn, _ := HSNDigits(lineHSN(l, lr))
		q, _ := ParseMilli(l.Qty)
		g := GenItem{ProductName: nameOf(lr), ProductDesc: strings.TrimSpace(l.Goods), HsnCode: json.Number(hsn),
			Quantity: json.Number(milli(q)), QtyUnit: l.Unit,
			CgstRate: json.Number("0"), SgstRate: json.Number("0"), IgstRate: json.Number("0"),
			CessRate: json.Number("0"), TaxableAmount: lr.Taxable.Number()}
		if m.FromState == m.ToState {
			half := lr.Rate / 2
			g.CgstRate, g.SgstRate = half.Number(), (lr.Rate - half).Number()
		} else {
			g.IgstRate = lr.Rate.Number()
		}
		r.ItemList = append(r.ItemList, g)
		taxable += lr.Taxable
		cg += lr.CGST
		sg += lr.SGST
		ig += lr.IGST
		cess += lr.Cess
		total += lr.Value
	}
	r.TotalValue, r.CgstValue, r.SgstValue, r.IgstValue, r.CessValue, r.TotInvValue =
		taxable.Number(), cg.Number(), sg.Number(), ig.Number(), cess.Number(), total.Number()
	return r
}

// portalDate turns YYYY-MM-DD into the DD/MM/YYYY the NIC system uses.
func portalDate(raw string) string {
	t, err := ParseDay(raw)
	if err != nil {
		return ""
	}
	return t.Format("02/01/2006")
}
