package terms

import (
	"strconv"
	"strings"
)

// DealForm is a deal exactly as typed. Every answer is a string so that a
// question left blank can be told apart from one answered "no" or "0": a
// blank is refused, never read as the reassuring answer.
type DealForm struct {
	Market         string `json:"market"` // IN or PH: the exporter's country
	Buyer          string `json:"buyer"`
	CountryCode    string `json:"countryCode"` // a code in the owner's table, or "" for a country not in it
	Currency       string `json:"currency"`
	OrderValue     string `json:"orderValue"`
	Outstanding    string `json:"outstanding"`
	AffordableLoss string `json:"affordableLoss"`
	OrdersOnTime   string `json:"ordersOnTime"`
	LateOrDispute  string `json:"lateOrDispute"` // yes / no
	CreditReport   string `json:"creditReport"`  // none / satisfactory / adverse
	CustomGoods    string `json:"customGoods"`   // yes / no
	CreditDays     string `json:"creditDays"`
	ExportKind     string `json:"exportKind"`
	StartDate      string `json:"startDate"`
	INR            string `json:"inr"`        // yes / no, India only
	ExtendedTo     string `json:"extendedTo"` // the bank's extended realisation date, optional
	Overdue1Yr     string `json:"overdue1yr"` // yes / no, India only
	HasCover       string `json:"hasCover"`   // yes / no
	CoverLimit     string `json:"coverLimit"`
	CoverPercent   string `json:"coverPercent"`
	HasLC          string `json:"hasLC"` // yes / no: a draft LC is on the table
	LCLatestShip   string `json:"lcLatestShip"`
	LCExpiry       string `json:"lcExpiry"`
	LCPresentation string `json:"lcPresentation"` // days; blank = the UCP 600 default
	LCDocsDays     string `json:"lcDocsDays"`
	LCBuyerDoc     string `json:"lcBuyerDoc"` // yes / no
}

// Deal is a deal after every answer has been checked.
type Deal struct {
	Market         string     `json:"market"`
	Buyer          string     `json:"buyer"`
	CountryCode    string     `json:"countryCode"`
	Currency       Currency   `json:"currency"`
	OrderValue     int64      `json:"orderValue"`
	Outstanding    int64      `json:"outstanding"`
	AffordableLoss int64      `json:"affordableLoss"`
	OrdersOnTime   int        `json:"ordersOnTime"`
	LateOrDispute  bool       `json:"lateOrDispute"`
	CreditReport   string     `json:"creditReport"`
	CustomGoods    bool       `json:"customGoods"`
	CreditDays     int        `json:"creditDays"`
	ExportKind     ExportKind `json:"exportKind"`
	Start          Date       `json:"start"`
	INR            bool       `json:"inr"`
	ExtendedTo     Date       `json:"extendedTo"`
	Overdue1Yr     bool       `json:"overdue1yr"`
	HasCover       bool       `json:"hasCover"`
	CoverLimit     int64      `json:"coverLimit"`
	CoverBP        int        `json:"coverBP"`
	LC             *LCTerms   `json:"lc,omitempty"`
}

// LCTerms are the parts of a draft letter of credit the tool checks.
type LCTerms struct {
	LatestShipment   Date `json:"latestShipment"`
	Expiry           Date `json:"expiry"`
	PresentationDays int  `json:"presentationDays"`
	DefaultPeriod    bool `json:"defaultPeriod"` // the LC states none, so UCP 600 art. 14(c)'s 21 days
	DocsDays         int  `json:"docsDays"`
	BuyerDocument    bool `json:"buyerDocument"`
}

// UCPDefaultPresentationDays is UCP 600 article 14(c): a presentation with an
// original transport document no later than 21 calendar days after shipment,
// and never later than the expiry date, unless the credit says otherwise.
const UCPDefaultPresentationDays = 21

// FormError lists every problem with a form at once.
type FormError struct{ Problems []string }

func (e *FormError) Error() string { return strings.Join(e.Problems, "; ") }

type formReader struct{ problems []string }

func (f *formReader) fail(msg string) { f.problems = append(f.problems, msg) }

func (f *formReader) yesNo(raw, question string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "yes":
		return true
	case "no":
		return false
	case "":
		f.fail("answer: " + question)
	default:
		f.fail(question + " needs yes or no, not " + strconv.Quote(raw))
	}
	return false
}

func (f *formReader) count(raw, what string, max int) int {
	s := strings.TrimSpace(raw)
	if s == "" {
		f.fail("give " + what + " (type 0 if none)")
		return 0
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > max {
		f.fail(what + " must be a whole number from 0 to " + strconv.Itoa(max) + ", not " + strconv.Quote(raw))
		return 0
	}
	return n
}

func (f *formReader) amount(raw, what string, cur Currency, mayBeZero bool) int64 {
	if cur.Code == "" {
		return 0 // the currency problem is already reported
	}
	if strings.TrimSpace(raw) == "" {
		if mayBeZero {
			f.fail("give " + what + " (type 0 if none)")
		} else {
			f.fail("give " + what)
		}
		return 0
	}
	v, err := ParseAmount(raw, cur.Exponent)
	if err != nil {
		f.fail(what + ": " + err.Error())
		return 0
	}
	if v == 0 && !mayBeZero {
		f.fail(what + " must be more than nought")
	}
	return v
}

func (f *formReader) date(raw, what string, required bool) Date {
	d, err := ParseDate(raw)
	if err != nil {
		f.fail(what + ": " + err.Error())
		return Date{}
	}
	if d.Zero() && required {
		f.fail("give " + what)
	}
	return d
}

// ParseDeal checks a typed deal. It never fills a blank with a default that
// would make the answer look safer.
func ParseDeal(in DealForm) (Deal, error) {
	f := &formReader{}
	d := Deal{Buyer: strings.Join(strings.Fields(in.Buyer), " "), CountryCode: strings.ToUpper(strings.TrimSpace(in.CountryCode))}

	switch m := strings.ToUpper(strings.TrimSpace(in.Market)); m {
	case "IN", "PH":
		d.Market = m
	case "":
		f.fail("say whether you export from India or the Philippines")
	default:
		f.fail(strconv.Quote(in.Market) + " is not IN or PH")
	}
	if d.CountryCode != "" && !codePattern.MatchString(d.CountryCode) {
		f.fail(strconv.Quote(in.CountryCode) + " is not a two-letter country code")
	}

	cur, err := FindCurrency(in.Currency)
	if err != nil {
		f.fail(err.Error())
	}
	d.Currency = cur
	d.OrderValue = f.amount(in.OrderValue, "the order value", cur, false)
	d.Outstanding = f.amount(in.Outstanding, "what this buyer already owes you", cur, true)
	d.AffordableLoss = f.amount(in.AffordableLoss, "the most you could lose on this buyer and stay in business", cur, true)

	d.OrdersOnTime = f.count(in.OrdersOnTime, "the number of earlier orders this buyer paid on time", 10000)
	d.LateOrDispute = f.yesNo(in.LateOrDispute, "has this buyer ever paid late or disputed a payment?")
	switch r := strings.ToLower(strings.TrimSpace(in.CreditReport)); r {
	case "none", "satisfactory", "adverse":
		d.CreditReport = r
	case "":
		f.fail("say whether you have a credit report on the buyer")
	default:
		f.fail(strconv.Quote(in.CreditReport) + " is not none, satisfactory or adverse")
	}
	d.CustomGoods = f.yesNo(in.CustomGoods, "are the goods made to this buyer's order (hard to sell to anyone else)?")
	d.CreditDays = f.count(in.CreditDays, "the days from shipment until the buyer pays", 3650)

	needStart := d.Market == "IN" || strings.EqualFold(strings.TrimSpace(in.HasLC), "yes")
	if d.Market == "IN" {
		kind, err := ParseExportKind(strings.TrimSpace(in.ExportKind))
		if err != nil {
			f.fail(err.Error())
		}
		d.ExportKind = kind
		d.INR = f.yesNo(in.INR, "is the export invoiced or settled in Indian rupees?")
		d.Overdue1Yr = f.yesNo(in.Overdue1Yr, "do you have export proceeds unrealised more than one year past their due (or extended) date?")
		d.ExtendedTo = f.date(in.ExtendedTo, "the bank's extended realisation date", false)
	} else {
		d.ExportKind = Goods
	}
	d.Start = f.date(in.StartDate, "the "+startLabel(d)+" (planned)", needStart)
	if !d.ExtendedTo.Zero() && !d.Start.Zero() && !d.ExtendedTo.After(d.Start) {
		f.fail("the bank's extended date must be after the " + startLabel(d))
	}

	d.HasCover = f.yesNo(in.HasCover, "do you hold credit insurance (ECGC or other) with a limit on this buyer?")
	if d.HasCover {
		d.CoverLimit = f.amount(in.CoverLimit, "the limit your insurer approved on this buyer", cur, false)
		if strings.TrimSpace(in.CoverPercent) == "" {
			f.fail("give the percentage of a loss your policy pays (it is in your policy; this tool has no figure)")
		} else if bp, err := ParsePercent(in.CoverPercent); err != nil {
			f.fail("cover percentage: " + err.Error())
		} else {
			d.CoverBP = bp
		}
	}

	if f.yesNo(in.HasLC, "is there a draft letter of credit to check?") {
		lc := &LCTerms{}
		lc.LatestShipment = f.date(in.LCLatestShip, "the LC's latest shipment date", false)
		lc.Expiry = f.date(in.LCExpiry, "the LC's expiry date", false)
		if strings.TrimSpace(in.LCPresentation) == "" {
			lc.PresentationDays, lc.DefaultPeriod = UCPDefaultPresentationDays, true
		} else {
			lc.PresentationDays = f.count(in.LCPresentation, "the LC's presentation period in days", 365)
		}
		lc.DocsDays = f.count(in.LCDocsDays, "the days after shipment you need to get every document to your bank", 365)
		lc.BuyerDocument = f.yesNo(in.LCBuyerDoc, "does the LC ask for a document only the buyer or their nominee can issue?")
		d.LC = lc
	}

	if len(f.problems) > 0 {
		return Deal{}, &FormError{f.problems}
	}
	return d, nil
}

func startLabel(d Deal) string {
	if d.Market == "IN" && d.ExportKind != "" {
		return d.ExportKind.StartLabel()
	}
	return "shipment date"
}
