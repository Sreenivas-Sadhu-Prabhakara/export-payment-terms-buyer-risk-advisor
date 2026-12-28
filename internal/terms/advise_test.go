package terms

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var today = NewDate(2026, time.December, 29)

// An established buyer in a category-0 country, small order, no credit asked.
func baseForm() DealForm {
	return DealForm{
		Market: "IN", Buyer: "Made-up Traders GmbH", CountryCode: "DE", Currency: "USD",
		OrderValue: "20,000", Outstanding: "0", AffordableLoss: "50,000",
		OrdersOnTime: "5", LateOrDispute: "no", CreditReport: "satisfactory", CustomGoods: "no",
		CreditDays: "60", ExportKind: "goods", StartDate: "2027-01-15", INR: "no", Overdue1Yr: "no",
		HasCover: "no", HasLC: "no",
	}
}

func germany() *Country {
	return &Country{Code: "DE", Name: "Germany", HighIncome: true, Source: "OECD list (made-up date for the test)", AsOf: NewDate(2026, time.December, 1)}
}

func mustDeal(t *testing.T, f DealForm) Deal {
	t.Helper()
	d, err := ParseDeal(f)
	if err != nil {
		t.Fatalf("ParseDeal: %v", err)
	}
	return d
}

func hasText(fs []Finding, part string) bool {
	for _, f := range fs {
		if strings.Contains(f.Text, part) {
			return true
		}
	}
	return false
}

func TestEstablishedBuyerSafeCountryGetsOpenAccount(t *testing.T) {
	a := Assess(mustDeal(t, baseForm()), germany(), DefaultPolicy(), today)
	if a.Recommended != OpenAccount || a.FixFirst {
		t.Fatalf("got %s fixFirst=%v blockers=%v", a.Recommended, a.FixFirst, a.Blockers)
	}
	if a.Realisation == nil || a.Realisation.Deadline != NewDate(2027, time.October, 15) || a.Realisation.Breach {
		t.Fatalf("realisation %+v", a.Realisation)
	}
	if !hasText(a.Safeguards, "ECGC") {
		t.Error("open account with no cover should suggest ECGC cover")
	}
}

// Risk 1: a country missing from the table must not read as safe.
func TestUnknownCountryIsNeverReadAsSafe(t *testing.T) {
	d := mustDeal(t, baseForm())
	d.CountryCode = "ZZ"
	a := Assess(d, nil, DefaultPolicy(), today)
	if a.Recommended.ExtendsCredit() {
		t.Fatalf("unknown country gave %s", a.Recommended)
	}
	if !hasText(a.Warnings, "Country risk not assessed") {
		t.Error("missing loud warning for an unknown country")
	}
	unrated := &Country{Code: "DE", Name: "Germany"}
	a = Assess(mustDeal(t, baseForm()), unrated, DefaultPolicy(), today)
	if a.Recommended.ExtendsCredit() || !hasText(a.Warnings, "no rating") {
		t.Fatalf("unrated row gave %s, warnings %v", a.Recommended, a.Warnings)
	}
}

func TestStaleRatingIsFlagged(t *testing.T) {
	c := germany()
	c.AsOf = NewDate(2026, time.January, 2)
	a := Assess(mustDeal(t, baseForm()), c, DefaultPolicy(), today)
	if !hasText(a.Warnings, "more than 180 days ago") {
		t.Error("a rating read a year ago must be flagged")
	}
}

func TestRestrictedCountryStopsTheDeal(t *testing.T) {
	c := germany()
	c.Restricted = true
	a := Assess(mustDeal(t, baseForm()), c, DefaultPolicy(), today)
	if !a.FixFirst || !hasText(a.Blockers, "restricted") {
		t.Fatal("restricted country must stop the deal")
	}
}

// Risk 4: exposure is what the buyer already owes plus this order.
func TestExposureCountsWhatIsAlreadyOwed(t *testing.T) {
	f := baseForm()
	f.Outstanding = "45,000" // 45,000 + 20,000 > 50,000
	a := Assess(mustDeal(t, f), germany(), DefaultPolicy(), today)
	if a.Exposure.Total.Minor != 6500000 || !a.Exposure.Exceeds || a.Recommended != DP {
		t.Fatalf("exposure %+v rec %s", a.Exposure, a.Recommended)
	}
}

// Insurance counts only up to the limit, times the cover, rounded down.
func TestCoverCountsOnlyUpToTheLimit(t *testing.T) {
	f := baseForm()
	f.Outstanding = "45,000"
	f.HasCover, f.CoverLimit, f.CoverPercent = "yes", "30,000", "90"
	a := Assess(mustDeal(t, f), germany(), DefaultPolicy(), today)
	// covered = 90% of min(65,000, 30,000) = 27,000; uninsured 38,000 <= 50,000
	if a.Exposure.Covered.Minor != 2700000 || a.Exposure.Uninsured.Minor != 3800000 || a.Exposure.Exceeds {
		t.Fatalf("%+v", a.Exposure)
	}
	if a.Recommended != OpenAccount || !hasText(a.Warnings, "above the insurer's limit") {
		t.Fatalf("rec %s warnings %v", a.Recommended, a.Warnings)
	}
	f.CoverLimit, f.CoverPercent, f.OrderValue, f.Outstanding = "100", "33.33", "0.03", "0"
	a = Assess(mustDeal(t, f), germany(), DefaultPolicy(), today)
	if a.Exposure.Covered.Minor != 0 { // 33.33% of 0.03 = 0.009999: no cover is counted that the policy does not give
		t.Fatalf("cover not rounded down: %+v", a.Exposure.Covered)
	}
}

func TestBuyerRecordCeilings(t *testing.T) {
	cases := []struct {
		onTime, report, late string
		want                 Method
	}{
		{"0", "none", "no", UnconfirmedLC},
		{"0", "none", "yes", UnconfirmedLC}, // a known late payer, nothing else known: never looser than a stranger
		{"0", "satisfactory", "no", DP},
		{"0", "satisfactory", "yes", DP},
		{"2", "none", "no", DA},
		{"3", "none", "no", OpenAccount},
		{"9", "satisfactory", "yes", DP},
		{"9", "adverse", "no", UnconfirmedLC},
	}
	for _, c := range cases {
		f := baseForm()
		f.OrdersOnTime, f.CreditReport, f.LateOrDispute = c.onTime, c.report, c.late
		a := Assess(mustDeal(t, f), germany(), DefaultPolicy(), today)
		if a.Recommended != c.want {
			t.Errorf("%+v: got %s", c, a.Recommended)
		}
		bound := false
		for _, cl := range a.Ceilings {
			if cl.Binding && cl.Factor == "Buyer's record" {
				bound = true
			}
		}
		if !bound {
			t.Errorf("%+v: the binding ceiling is not shown", c)
		}
	}
}

// Every ceiling must say what it rests on — no bare verdict.
func TestEveryCeilingNamesItsBasis(t *testing.T) {
	f := baseForm()
	f.Overdue1Yr = "yes"
	a := Assess(mustDeal(t, f), germany(), DefaultPolicy(), today)
	for _, c := range a.Ceilings {
		if c.Basis == "" || c.Why == "" {
			t.Errorf("ceiling without basis: %+v", c)
		}
		if c.Basis == Law && c.Source == "" {
			t.Errorf("law ceiling without source: %+v", c)
		}
	}
}

// Risk 2: FEMA regulation 13 allows only full advance or an irrevocable LC.
func TestRegulation13CapsAtLC(t *testing.T) {
	f := baseForm()
	f.Overdue1Yr = "yes"
	a := Assess(mustDeal(t, f), germany(), DefaultPolicy(), today)
	if a.Recommended != UnconfirmedLC {
		t.Fatalf("got %s", a.Recommended)
	}
	if a.Ceilings[len(a.Ceilings)-1].Basis != Law {
		t.Error("the regulation 13 ceiling must be marked as law")
	}
}

// Risk 2: a tenor past the realisation deadline must stop the deal.
func TestTenorPastRealisationDeadlineBlocks(t *testing.T) {
	f := baseForm()
	f.CreditDays = "300" // 15 Jan 2027 + 300 days = 11 Nov 2027, after 15 Oct 2027
	a := Assess(mustDeal(t, f), germany(), DefaultPolicy(), today)
	if !a.FixFirst || !a.Realisation.Breach || a.Realisation.MaxCreditDays != 273 {
		t.Fatalf("%+v", a.Realisation)
	}
	if !hasText(a.Blockers, "Agree at most 273 days") || hasText(a.Blockers, "15 months") || hasText(a.Blockers, "18 months") {
		t.Fatalf("blockers %v", a.Blockers)
	}
	f.INR = "yes" // 12 months: deadline 15 Jan 2028
	a = Assess(mustDeal(t, f), germany(), DefaultPolicy(), today)
	if a.FixFirst || a.Realisation.Deadline != NewDate(2028, time.January, 15) {
		t.Fatalf("rupee export: %+v %v", a.Realisation, a.Blockers)
	}
	f.INR, f.ExtendedTo = "no", "2027-12-31"
	a = Assess(mustDeal(t, f), germany(), DefaultPolicy(), today)
	if a.FixFirst || !a.Realisation.Extended {
		t.Fatalf("extension: %+v", a.Realisation)
	}
}

func TestServicesRunFromInvoiceAndWarnAboutDeclaration(t *testing.T) {
	f := baseForm()
	f.ExportKind = "services"
	a := Assess(mustDeal(t, f), germany(), DefaultPolicy(), today)
	if a.Realisation.StartLabel != "invoice date" || !hasText(a.Warnings, "Second Amendment") {
		t.Fatalf("%+v %v", a.Realisation, a.Warnings)
	}
}

func TestPhilippinesSkipsFEMAAndSaysBSPIsNotChecked(t *testing.T) {
	f := baseForm()
	f.Market, f.ExportKind, f.INR, f.Overdue1Yr, f.StartDate = "PH", "", "", "", ""
	a := Assess(mustDeal(t, f), germany(), DefaultPolicy(), today)
	if a.Realisation != nil || !hasText(a.Warnings, "BSP") {
		t.Fatalf("%+v %v", a.Realisation, a.Warnings)
	}
}

// Risk 3: an LC the exporter cannot comply with.
func TestLCDatesAndDocuments(t *testing.T) {
	f := baseForm()
	f.OrdersOnTime, f.CreditReport = "0", "none" // advice: an LC
	f.HasLC, f.LCLatestShip, f.LCExpiry, f.LCDocsDays, f.LCBuyerDoc = "yes", "2027-01-31", "2027-03-31", "18", "no"
	a := Assess(mustDeal(t, f), germany(), DefaultPolicy(), today)
	// no period stated: 21 days after 15 Jan = 5 Feb; docs ready 2 Feb: 3 spare days.
	if !a.LC.Workable || a.LC.PresentBy != NewDate(2027, time.February, 5) || a.LC.SpareDays != 3 || !a.LC.Terms.DefaultPeriod {
		t.Fatalf("%+v", a.LC)
	}
	if !hasText(a.Warnings, "3 spare day") {
		t.Error("a tight margin must be warned about")
	}
	f.LCDocsDays = "25"
	a = Assess(mustDeal(t, f), germany(), DefaultPolicy(), today)
	if a.LC.Workable || !a.FixFirst || !hasText(a.Blockers, "art. 14(c)") {
		t.Fatalf("25 days needed against 21: %+v %v", a.LC, a.Blockers)
	}
	f.LCDocsDays, f.LCExpiry, f.LCPresentation = "10", "2027-01-20", "21" // expiry cuts the period short
	a = Assess(mustDeal(t, f), germany(), DefaultPolicy(), today)
	if a.LC.Workable || a.LC.PresentBy != NewDate(2027, time.January, 20) || !hasText(a.Blockers, "expiry date") {
		t.Fatalf("expiry: %+v", a.LC)
	}
	f.LCExpiry, f.LCLatestShip = "2027-03-31", "2027-01-10"
	a = Assess(mustDeal(t, f), germany(), DefaultPolicy(), today)
	if a.LC.Workable || !hasText(a.Blockers, "latest shipment date") {
		t.Fatal("shipping after the latest shipment date")
	}
	f.LCLatestShip, f.LCBuyerDoc = "2027-01-31", "yes"
	a = Assess(mustDeal(t, f), germany(), DefaultPolicy(), today)
	if a.LC.Workable || !hasText(a.Blockers, "only the buyer") {
		t.Fatal("buyer-issued document")
	}
	f.LCBuyerDoc, f.LCExpiry = "no", ""
	a = Assess(mustDeal(t, f), germany(), DefaultPolicy(), today)
	if a.LC.Workable || !hasText(a.Blockers, "6(d)(i)") {
		t.Fatal("no expiry date")
	}
}

func TestLCProblemsOnlyWarnWhenAdviceIsNotLC(t *testing.T) {
	f := baseForm()
	f.HasLC, f.LCExpiry, f.LCDocsDays, f.LCBuyerDoc = "yes", "2027-03-31", "30", "no"
	a := Assess(mustDeal(t, f), germany(), DefaultPolicy(), today)
	if a.FixFirst || a.LC.Workable || !hasText(a.Warnings, "art. 14(c)") {
		t.Fatalf("%v %v", a.Blockers, a.Warnings)
	}
}

func TestConfirmationAdvisedForPoorCountry(t *testing.T) {
	c := &Country{Code: "XA", Name: "Made-up Republic", Rated: true, Rating: 6, Source: "test", AsOf: today}
	a := Assess(mustDeal(t, baseForm()), c, DefaultPolicy(), today)
	if a.Recommended != ConfirmedLC || !hasText(a.Safeguards, "art. 8") {
		t.Fatalf("%s %v", a.Recommended, a.Safeguards)
	}
	c.Rating = 7
	a = Assess(mustDeal(t, baseForm()), c, DefaultPolicy(), today)
	if a.Recommended != Advance || !hasText(a.Safeguards, "Regulation 10(1)") || !hasText(a.Warnings, "gives no credit period") {
		t.Fatalf("%s %v %v", a.Recommended, a.Safeguards, a.Warnings)
	}
}

func TestPartAdvanceSplitsExactly(t *testing.T) {
	f := baseForm()
	f.CustomGoods, f.OrderValue = "yes", "10,000.01"
	a := Assess(mustDeal(t, f), germany(), DefaultPolicy(), today)
	if a.PartAdvance == nil || a.PartAdvance.Advance.Minor != 300001 || a.PartAdvance.Balance.Minor != 700000 {
		t.Fatalf("%+v", a.PartAdvance)
	}
	if a.PartAdvance.Advance.Minor+a.PartAdvance.Balance.Minor != a.Exposure.Order.Minor {
		t.Error("advance and balance must add up to the order")
	}
}

// Risk 6: a blank answer is refused, never read as the reassuring one.
func TestBlanksAreRefusedNotDefaulted(t *testing.T) {
	for _, blank := range []func(*DealForm){
		func(f *DealForm) { f.Outstanding = "" },
		func(f *DealForm) { f.AffordableLoss = "" },
		func(f *DealForm) { f.Overdue1Yr = "" },
		func(f *DealForm) { f.LateOrDispute = "" },
		func(f *DealForm) { f.CreditReport = "" },
		func(f *DealForm) { f.StartDate = "" },
		func(f *DealForm) { f.INR = "" },
		func(f *DealForm) { f.HasCover = "yes" }, // cover with no limit or percentage
		func(f *DealForm) { f.OrderValue = "1,5" },
		func(f *DealForm) { f.Currency = "XYZ" },
	} {
		f := baseForm()
		blank(&f)
		_, err := ParseDeal(f)
		var fe *FormError
		if !errors.As(err, &fe) || len(fe.Problems) == 0 {
			t.Errorf("%+v was accepted", f)
		}
	}
	f := baseForm()
	f.Outstanding, f.AffordableLoss, f.Overdue1Yr = "", "", ""
	_, err := ParseDeal(f)
	var fe *FormError
	if !errors.As(err, &fe) || len(fe.Problems) != 3 {
		t.Errorf("every problem should be listed at once: %v", err)
	}
}
