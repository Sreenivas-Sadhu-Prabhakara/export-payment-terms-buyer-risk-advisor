package terms

import (
	"fmt"
)

// Basis says where a ceiling or finding comes from, so no line of the advice
// reads as law when it is this tool's convention or the owner's own figure.
type Basis string

const (
	Law        Basis = "law"        // a regulation, with its source
	UCP600     Basis = "ucp600"     // ICC Uniform Customs and Practice for Documentary Credits, 2007 revision
	Convention Basis = "convention" // this tool's starting policy, editable, not a rule of anyone
	YourInput  Basis = "your-input" // follows from a figure the owner typed
)

// UCPSource is where the UCP 600 rules can be read.
const UCPSource = "https://library.iccwbo.org/content/tfb/RULES/tfb-ucp600-rules.htm"

// Money is an amount with its printed form.
type Money struct {
	Minor int64  `json:"minor"`
	Text  string `json:"text"`
}

func money(c Currency, v int64) Money {
	return Money{v, c.Code + " " + FormatAmount(v, c.Exponent)}
}

// Ceiling is one factor's limit: the riskiest method it allows, and why.
type Ceiling struct {
	Factor  string `json:"factor"`
	Allows  Method `json:"allows"`
	Label   string `json:"label"`
	Why     string `json:"why"`
	Basis   Basis  `json:"basis"`
	Source  string `json:"source,omitempty"`
	Binding bool   `json:"binding"` // this ceiling is the one the advice sits at
}

// Finding is a blocker, a warning or a safeguard.
type Finding struct {
	Text   string `json:"text"`
	Basis  Basis  `json:"basis"`
	Source string `json:"source,omitempty"`
}

// Exposure is what the buyer would owe if the goods go before the money.
type Exposure struct {
	Order      Money  `json:"order"`
	Already    Money  `json:"already"`
	Total      Money  `json:"total"`
	Covered    Money  `json:"covered"`
	Uninsured  Money  `json:"uninsured"`
	Affordable Money  `json:"affordable"`
	Exceeds    bool   `json:"exceeds"`
	Working    string `json:"working"`
}

// Split is a part advance and the balance.
type Split struct {
	Percent   string `json:"percent"`
	Advance   Money  `json:"advance"`
	Balance   Money  `json:"balance"`
	BalanceBy string `json:"balanceBy"`
}

// Realisation is the FEMA check of the tenor the buyer asked for.
type Realisation struct {
	Period        Period `json:"period"`
	Start         Date   `json:"start"`
	StartLabel    string `json:"startLabel"`
	Deadline      Date   `json:"deadline"`
	Extended      bool   `json:"extended"`
	Due           Date   `json:"due"`
	MaxCreditDays int    `json:"maxCreditDays"`
	Breach        bool   `json:"breach"`
}

// LCCheck is the check of a draft LC against what the exporter can do.
type LCCheck struct {
	Terms              LCTerms `json:"terms"`
	PresentBy          Date    `json:"presentBy"`
	DocsReady          Date    `json:"docsReady"`
	SpareDays          int     `json:"spareDays"`
	Workable           bool    `json:"workable"`
	RecommendationIsLC bool    `json:"recommendationIsLC"`
}

// Advice is the whole answer for one deal.
type Advice struct {
	Today            Date         `json:"today"`
	Recommended      Method       `json:"recommended"`
	RecommendedLabel string       `json:"recommendedLabel"`
	FixFirst         bool         `json:"fixFirst"`
	Country          *Country     `json:"country"`
	CountryText      string       `json:"countryText"`
	Ceilings         []Ceiling    `json:"ceilings"`
	Blockers         []Finding    `json:"blockers"`
	Warnings         []Finding    `json:"warnings"`
	Safeguards       []Finding    `json:"safeguards"`
	Exposure         Exposure     `json:"exposure"`
	PartAdvance      *Split       `json:"partAdvance"`
	Realisation      *Realisation `json:"realisation"`
	LC               *LCCheck     `json:"lc"`
}

// Assess works out the advice for a deal. country is the owner's table row for
// the buyer's country, or nil when the country is not in the table. today is
// the day of the request, never a stored one.
func Assess(d Deal, country *Country, p Policy, today Date) Advice {
	a := Advice{Today: today, Ceilings: []Ceiling{}, Blockers: []Finding{}, Warnings: []Finding{}, Safeguards: []Finding{}}
	cur := d.Currency
	add := func(factor string, m Method, why string, b Basis, src string) {
		a.Ceilings = append(a.Ceilings, Ceiling{Factor: factor, Allows: m, Label: m.Label(), Why: why, Basis: b, Source: src})
	}
	block := func(text string, b Basis, src string) { a.Blockers = append(a.Blockers, Finding{text, b, src}) }
	warn := func(text string, b Basis, src string) { a.Warnings = append(a.Warnings, Finding{text, b, src}) }
	guard := func(text string, b Basis, src string) { a.Safeguards = append(a.Safeguards, Finding{text, b, src}) }

	// ---- country ----
	if country == nil {
		a.CountryText = "not in your rating table"
		add("Buyer's country", p.CountryCeiling[Unrated],
			"The buyer's country is not in your rating table, so its risk is unknown. Until you add it with a rating, it is judged like a poorly rated country.", Convention, "")
		warn("Country risk not assessed: the buyer's country is not in your rating table. Add it under Country ratings, from a source you name.", YourInput, "")
	} else {
		c := *country
		a.Country = &c
		a.CountryText = c.Name + " (" + c.Code + "): " + c.RatingText()
		if r, ok := c.Effective(); ok {
			add("Buyer's country", p.CountryCeiling[r],
				fmt.Sprintf("%s is %s, from %q read on %s. Your policy allows at most %s for that rating.", c.Name, c.RatingText(), c.Source, c.AsOf, p.CountryCeiling[r].Label()), Convention, "")
			if c.Stale(today, p.StaleDays) {
				warn(fmt.Sprintf("The rating for %s was read on %s, more than %d days ago. Ratings are reviewed several times a year: check the current list.", c.Name, c.AsOf, p.StaleDays), Convention, "")
			}
		} else {
			add("Buyer's country", p.CountryCeiling[Unrated],
				c.Name+" is in your table with no rating, so its risk is unknown. Until you enter one, it is judged like a poorly rated country.", Convention, "")
			warn("Country risk not assessed: "+c.Name+" has no rating in your table.", YourInput, "")
		}
		if c.Restricted {
			block(fmt.Sprintf("You marked %s as restricted. Screen the buyer, its bank and the country, and settle whether you may ship at all, before agreeing any terms.", c.Name), YourInput, "")
		}
	}

	// ---- buyer ----
	switch {
	case d.CreditReport == "adverse":
		add("Buyer's record", UnconfirmedLC, "The credit report on the buyer is adverse. A letter of credit puts a bank's undertaking in place of the buyer's.", Convention, "")
	// Before the late-payer case: a late payer with nothing else known must not get looser terms than a stranger.
	case d.OrdersOnTime == 0 && d.CreditReport == "none":
		add("Buyer's record", UnconfirmedLC, "No order from this buyer has been paid on time and there is no credit report: nothing shows that they pay.", Convention, "")
	case d.LateOrDispute:
		add("Buyer's record", DP, "This buyer has paid late or disputed a payment before. Under D/P the documents, and so the goods, stay with the bank until the buyer pays.", Convention, "")
	case d.OrdersOnTime == 0:
		add("Buyer's record", DP, "A first order. The credit report is satisfactory, but there is no payment history with you yet.", Convention, "")
	case d.OrdersOnTime < p.RepeatOrders:
		add("Buyer's record", DA, fmt.Sprintf("%d earlier order(s) paid on time; your policy counts a buyer as established after %d.", d.OrdersOnTime, p.RepeatOrders), Convention, "")
	default:
		add("Buyer's record", OpenAccount, fmt.Sprintf("%d earlier orders paid on time and no late payment or dispute.", d.OrdersOnTime), Convention, "")
	}

	// ---- exposure ----
	total := d.Outstanding + d.OrderValue
	var covered int64
	working := fmt.Sprintf("Already owed %s + this order %s = %s at risk if the goods go before the money.",
		money(cur, d.Outstanding).Text, money(cur, d.OrderValue).Text, money(cur, total).Text)
	if d.HasCover {
		base := min(total, d.CoverLimit)
		covered = ShareDown(base, d.CoverBP)
		working += fmt.Sprintf(" Insured: %s of the approved limit %s counts (the lower of limit and exposure), × %s cover = %s, rounded down to the minor unit.",
			money(cur, base).Text, money(cur, d.CoverLimit).Text, FormatPercent(d.CoverBP), money(cur, covered).Text)
		if total > d.CoverLimit {
			warn(fmt.Sprintf("Your exposure %s is above the insurer's limit on this buyer %s: the part above the limit is not insured at all.", money(cur, total).Text, money(cur, d.CoverLimit).Text), YourInput, "")
		}
		guard("Insurance pays only on its own terms: the buyer limit in force at shipment, declarations and premium paid on time, the waiting period before a claim, and the risks it names. Check them in your policy; this tool has not.", Convention, "")
	}
	uninsured := total - covered
	a.Exposure = Exposure{
		Order: money(cur, d.OrderValue), Already: money(cur, d.Outstanding), Total: money(cur, total),
		Covered: money(cur, covered), Uninsured: money(cur, uninsured), Affordable: money(cur, d.AffordableLoss),
		Exceeds: uninsured > d.AffordableLoss, Working: working,
	}
	if a.Exposure.Exceeds {
		add("Exposure", DP, fmt.Sprintf("Uninsured exposure %s is more than the %s you said you could lose. Giving credit (D/A or open account) would bet the business on this buyer.",
			a.Exposure.Uninsured.Text, a.Exposure.Affordable.Text), YourInput, "")
	} else {
		add("Exposure", OpenAccount, fmt.Sprintf("Uninsured exposure %s is within the %s you said you could lose.", a.Exposure.Uninsured.Text, a.Exposure.Affordable.Text), YourInput, "")
	}

	// ---- India: FEMA ----
	if d.Market == "IN" {
		if d.Overdue1Yr {
			add("FEMA, unrealised exports", UnconfirmedLC, Regulation13+". You said this applies to you.", Law, FEMASource)
		}
		a.Realisation = realisation(d, &a, warn, block)
	} else {
		warn("Philippine foreign-exchange rules (BSP Manual of Regulations on Foreign Exchange Transactions) are not checked by this tool. Ask your bank how it will handle these terms.", Convention, "https://www.bsp.gov.ph")
	}

	// ---- the answer: the safest ceiling ----
	a.Recommended = OpenAccount
	for _, c := range a.Ceilings {
		a.Recommended = min(a.Recommended, c.Allows)
	}
	for i := range a.Ceilings {
		a.Ceilings[i].Binding = a.Ceilings[i].Allows == a.Recommended
	}
	a.RecommendedLabel = a.Recommended.Label()

	// ---- LC ----
	if d.LC != nil {
		a.LC = checkLC(d, *d.LC, a.Recommended, block, warn)
	}

	// ---- part advance and safeguards ----
	newBuyer := d.OrdersOnTime == 0
	if a.Recommended != Advance && (d.CustomGoods || newBuyer) && p.PartAdvanceBP > 0 {
		adv := ShareUp(d.OrderValue, p.PartAdvanceBP)
		why := "the goods are made to order"
		if !d.CustomGoods {
			why = "this is a first order"
		} else if newBuyer {
			why = "the goods are made to order and this is a first order"
		}
		a.PartAdvance = &Split{Percent: FormatPercent(p.PartAdvanceBP), Advance: money(cur, adv), Balance: money(cur, d.OrderValue-adv), BalanceBy: a.Recommended.Label()}
		guard(fmt.Sprintf("Ask for a %s advance (%s) before you start, because %s; the balance %s by %s. The advance is rounded up to the minor unit. The percentage is your policy's, not a rule.",
			a.PartAdvance.Percent, a.PartAdvance.Advance.Text, why, a.PartAdvance.Balance.Text, a.Recommended.Label()), Convention, "")
	}
	if d.Market == "IN" && (a.Recommended == Advance || a.PartAdvance != nil) {
		guard(Regulation10+".", Law, FEMASource)
	}
	switch a.Recommended {
	case ConfirmedLC:
		guard("Ask your own bank to add its confirmation. A confirming bank gives its own undertaking to honour a complying presentation (UCP 600 art. 8), on top of the issuing bank's (art. 7). Agree in the contract who pays the confirmation charge.", UCP600, UCPSource)
	case UnconfirmedLC:
		guard("Payment rests on the issuing bank alone (UCP 600 art. 7). If your bank does not know that bank, ask it to confirm the credit.", UCP600, UCPSource)
	}
	if a.Recommended.IsLC() {
		guard("Before you accept the LC, read every document it calls for and every date in it against what you can actually produce. A credit is irrevocable even if it does not say so (UCP 600 art. 3), and so is its wording once you ship against it.", UCP600, UCPSource)
	}
	if a.Recommended.ExtendsCredit() && !d.HasCover {
		if d.Market == "IN" {
			guard("Ask ECGC for cover with a limit on this buyer before you give credit. Cover percentages, premium and claim waiting periods are ECGC's: this tool holds none of them.", Convention, "https://www.ecgc.in")
		} else {
			guard("Ask a credit insurer for cover with a limit on this buyer before you give credit. Cover and premium are the insurer's figures: this tool holds none.", Convention, "")
		}
	}
	if d.CreditReport == "none" && a.Recommended.ExtendsCredit() {
		guard("Get a credit report on the buyer before you give credit.", Convention, "")
	}
	if a.Recommended == DP || a.Recommended == DA {
		guard("Under a collection the bank does not promise to pay. If the buyer refuses the documents, your goods sit at a foreign port at your cost: know who will clear, store or reship them.", Convention, "")
	}
	if d.CreditDays > 0 && (a.Recommended == Advance || a.Recommended == DP) {
		warn(fmt.Sprintf("The buyer asked to pay %d days after shipment. %s gives no credit period, so this advice means refusing that tenor, or offering it only under a usance letter of credit.", d.CreditDays, a.Recommended.Label()), Convention, "")
	}

	a.FixFirst = len(a.Blockers) > 0
	return a
}

func realisation(d Deal, a *Advice, warn, block func(string, Basis, string)) *Realisation {
	p := RealisationPeriod(d.Start, d.INR)
	r := &Realisation{Period: p, Start: d.Start, StartLabel: d.ExportKind.StartLabel(), Extended: !d.ExtendedTo.Zero()}
	r.Deadline = p.Deadline(d.Start, d.ExtendedTo)
	r.Due = d.Start.AddDays(d.CreditDays)
	if p.Secondary {
		warn("The realisation period for an export on "+d.Start.String()+" is taken from a secondary source: "+p.Note, Law, p.Source)
	}
	if r.Deadline.Zero() {
		warn("Realisation period not checked: "+p.Note, Law, FEMASource)
		return r
	}
	r.MaxCreditDays = d.Start.DaysUntil(r.Deadline)
	if r.Due.After(r.Deadline) {
		r.Breach = true
		what := fmt.Sprintf("%d months from the %s (%s, %s)", p.Months, r.StartLabel, p.Rule, FEMANotification)
		if r.Extended {
			what = "the extended date your bank gave"
		}
		block(fmt.Sprintf("The buyer's %d days put payment on %s, after the realisation deadline %s: %s. Agree at most %d days, or get your bank's extension first.",
			d.CreditDays, r.Due, r.Deadline, what, r.MaxCreditDays), Law, FEMASource)
	}
	if d.ExportKind == Services {
		warn("For services, the export declaration rules changed on 2 November 2026 (Second Amendment, effective 1 October 2026): for resident individuals, and for others where the remittance is up to Rs 10 lakh, it is treated as filed once the bank has the receipt information. This tool does not prepare it.", Law, FEMASource)
	}
	return r
}

func checkLC(d Deal, t LCTerms, rec Method, block, warn func(string, Basis, string)) *LCCheck {
	c := &LCCheck{Terms: t, RecommendationIsLC: rec.IsLC(), Workable: true}
	// An LC problem stops the deal only when the advice is an LC; otherwise it is a warning about the LC on the table.
	no := func(text string, b Basis) {
		c.Workable = false
		src := ""
		if b == UCP600 {
			src = UCPSource
		}
		if rec.IsLC() {
			block(text, b, src)
		} else {
			warn(text, b, src)
		}
	}
	if t.Expiry.Zero() {
		no("The draft LC states no expiry date. A credit must state an expiry date for presentation (UCP 600 art. 6(d)(i)): ask for one.", UCP600)
	}
	if !t.LatestShipment.Zero() && d.Start.After(t.LatestShipment) {
		no(fmt.Sprintf("You plan to ship on %s, after the LC's latest shipment date %s. Get the date amended before you ship, or the documents will not comply.", d.Start, t.LatestShipment), UCP600)
	}
	c.PresentBy = d.Start.AddDays(t.PresentationDays)
	period := fmt.Sprintf("the LC's %d-day presentation period", t.PresentationDays)
	if t.DefaultPeriod {
		period = "the 21 days after shipment of UCP 600 art. 14(c), because the LC states no period of its own"
	}
	if !t.Expiry.Zero() && t.Expiry.Before(c.PresentBy) {
		c.PresentBy = t.Expiry
		period = "the LC's expiry date, which comes before the end of the presentation period"
	}
	c.DocsReady = d.Start.AddDays(t.DocsDays)
	c.SpareDays = c.DocsReady.DaysUntil(c.PresentBy)
	if c.SpareDays < 0 {
		no(fmt.Sprintf("You need %d days after shipment to get the documents to your bank (%s), but must present by %s, set by %s. Ask for a longer presentation period or a later expiry.",
			t.DocsDays, c.DocsReady, c.PresentBy, period), UCP600)
	} else if c.SpareDays <= 3 {
		warn(fmt.Sprintf("Only %d spare day(s) between your documents being ready (%s) and the last day to present (%s). One late courier or a bank holiday breaks it.", c.SpareDays, c.DocsReady, c.PresentBy), YourInput, "")
	}
	if t.BuyerDocument {
		no("The LC calls for a document only the buyer or its nominee can issue. The buyer can then stop payment by not issuing it. Ask for it to be deleted, or replaced by an independent inspection certificate.", Convention)
	}
	if !rec.IsLC() {
		warn("You entered a draft LC but the advice is "+rec.Label()+". The LC check below still applies if you go ahead with the LC.", Convention, "")
	}
	return c
}
