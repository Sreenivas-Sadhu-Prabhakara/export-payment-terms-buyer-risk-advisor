package terms

import (
	"fmt"
	"time"
)

// This file holds the only statutory periods the tool applies to an Indian
// exporter's terms. Every figure is dated, carries its source, and says
// whether that source is primary. Nothing else in the tool states a period.

// FEMANotification names the regulations the period comes from.
const FEMANotification = "Foreign Exchange Management (Export and Import of Goods and Services) Regulations, 2026, Notification No. FEMA 23(R)/2026-RB, as amended to 2 November 2026"

// FEMASource is the Reserve Bank of India's published text, read on 29 December 2026.
const FEMASource = "https://www.rbi.org.in/Scripts/NotificationUser.aspx?Id=13277"

// ExportKind decides from which date the realisation period runs.
type ExportKind string

const (
	Goods          ExportKind = "goods"           // from the date of shipment
	GoodsWarehouse ExportKind = "goods-warehouse" // goods sent to a warehouse abroad: from the date of sale
	Services       ExportKind = "services"        // from the date of invoice
)

// StartLabel is what the start date means for that kind of export.
func (k ExportKind) StartLabel() string {
	switch k {
	case GoodsWarehouse:
		return "date of sale from the warehouse abroad"
	case Services:
		return "invoice date"
	default:
		return "shipment date"
	}
}

// ParseExportKind refuses anything not listed.
func ParseExportKind(raw string) (ExportKind, error) {
	switch k := ExportKind(raw); k {
	case Goods, GoodsWarehouse, Services:
		return k, nil
	case "":
		return "", fmt.Errorf("say whether this is an export of goods, goods to a warehouse abroad, or services")
	}
	return "", fmt.Errorf("%q is not a kind of export this tool knows", raw)
}

// Period is the realisation period that applies to one export.
type Period struct {
	Held      bool   `json:"held"`      // false: this tool has no period for that date and currency
	Months    int    `json:"months"`    // calendar months from the start date
	Rule      string `json:"rule"`      // the instrument and regulation
	Source    string `json:"source"`    // where it was read
	Secondary bool   `json:"secondary"` // true when only a secondary source states it
	Note      string `json:"note"`
}

type periodRow struct {
	from, to  Date // inclusive; zero "to" means open-ended
	inrOnly   bool // the row applies only to rupee-invoiced or rupee-settled exports
	fcyOnly   bool
	months    int
	rule      string
	source    string
	secondary bool
}

// periods is keyed on the start date and settlement currency. The January
// 2026 text said 15 and 18 months but was cut back before it took effect, so
// neither figure appears for any export from 1 October 2026.
var periods = []periodRow{
	{from: NewDate(2026, time.October, 1), fcyOnly: true, months: 9,
		rule: "Regulation 5(1)", source: FEMASource},
	{from: NewDate(2026, time.October, 1), inrOnly: true, months: 12,
		rule: "Regulation 5(1), proviso (invoiced or settled in Indian rupees)", source: FEMASource},
	// Exports before 1 October 2026 fell under the 2015 regulations and their
	// amendments. Only secondary sources were found for these buckets, and
	// none for rupee exports, so a rupee export before that date is not held.
	{from: NewDate(2026, time.June, 5), to: NewDate(2026, time.September, 30), fcyOnly: true, months: 9,
		rule: "FEMA 23(R)/2015-RB as amended (secondary source)", source: "https://www.xflowpay.com/blog/realisation-and-repatriation-of-export-proceeds", secondary: true},
	{from: NewDate(2025, time.November, 14), to: NewDate(2026, time.June, 4), fcyOnly: true, months: 15,
		rule: "FEMA 23(R)/2015-RB as amended (secondary source)", source: "https://www.corplawupdates.in/updates/fema-export-realisation-period-9-months-first-amendment-2026", secondary: true},
	{from: NewDate(1990, time.January, 1), to: NewDate(2025, time.November, 13), fcyOnly: true, months: 9,
		rule: "FEMA 23(R)/2015-RB (secondary source)", source: "https://www.xflowpay.com/blog/realisation-and-repatriation-of-export-proceeds", secondary: true},
}

// RealisationPeriod picks the period for an export starting on start, invoiced
// or settled in rupees or not.
func RealisationPeriod(start Date, inr bool) Period {
	for _, row := range periods {
		if start.Before(row.from) || (!row.to.Zero() && start.After(row.to)) {
			continue
		}
		if (row.inrOnly && !inr) || (row.fcyOnly && inr) {
			continue
		}
		p := Period{Held: true, Months: row.months, Rule: row.rule, Source: row.source, Secondary: row.secondary}
		if row.secondary {
			p.Note = "Only a secondary source states this period for exports on that date. Confirm it with your bank."
		}
		return p
	}
	return Period{Note: "This tool holds no realisation period for a rupee export dated before 1 October 2026. Ask your bank."}
}

// Deadline is the last day for realisation: the bank's extended date when one
// was given, else start plus the period's months, clamped to month end.
func (p Period) Deadline(start, extendedTo Date) Date {
	if !extendedTo.Zero() {
		return extendedTo
	}
	if !p.Held {
		return Date{}
	}
	return start.AddMonths(p.Months)
}

// Regulation13 is the restriction on an exporter with old unrealised proceeds.
const Regulation13 = "Regulation 13: if export proceeds remain unrealised beyond one year from the due date of realisation (or the extended date), further exports only against full advance or an irrevocable letter of credit"

// Regulation10 is the routing rule for advances.
const Regulation10 = "Regulation 10(1): an advance received for an export, and the export realisation, go through the same authorised dealer bank (you may change bank by telling both)"
