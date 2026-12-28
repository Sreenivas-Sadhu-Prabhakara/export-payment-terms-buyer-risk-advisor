# Export Payment-Terms & Buyer-Risk Advisor

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/), free and open-source tools for micro and small businesses in India and the Philippines.

## What it does

You enter a deal: the buyer's country, the order value, what the buyer already owes, the relationship, the tenor the buyer asks for and, optionally, a draft letter of credit. The tool recommends a payment method, from safest to riskiest: full advance, confirmed irrevocable LC, unconfirmed irrevocable LC, D/P, D/A, open account.

Each factor sets the riskiest method it allows, and the advice is the safest of those limits. The factors are the country's rating, the buyer's record, the uninsured exposure against the most you could lose, and FEMA regulation 13 for Indian exporters. Every limit is shown with its reason and its basis (law, UCP 600, your figures, or this tool's convention), and the one that decides is marked.

The tool then checks:
- **the tenor against the FEMA realisation deadline** (India), from a dated table keyed on the export date and the settlement currency, with your bank's extension if you have one;
- **a draft LC against what you can do**: the latest shipment date, the presentation period (21 days under UCP 600 art. 14(c) when none is stated) cut short by the expiry, and documents only the buyer can issue.

It suggests safeguards: a part advance, confirmation, ECGC or credit-insurance cover, a credit report, and routing advances through one bank (FEMA regulation 10(1)). A result can be saved as a memo that keeps its own copy of the country row and the policy.

## Who it's for

Exporters in India and the Philippines negotiating payment terms with new overseas buyers, without a trade-finance department.

## The rules it implements

| Rule | What the tool does with it | Source | Read on |
|---|---|---|---|
| FEMA (Export and Import of Goods and Services) Regulations, 2026, FEMA 23(R)/2026-RB, reg. 5(1) | 9 months from shipment (goods), invoice (services) or sale (goods to a warehouse abroad); in force from 1 Oct 2026 | https://www.rbi.org.in/Scripts/NotificationUser.aspx?Id=13277 | 2026-12-29 |
| Same, reg. 5(1) proviso | 12 months if invoiced or settled in INR; the AD bank may extend (user enters the extended date) | same | 2026-12-29 |
| Same, reg. 13 | Proceeds unrealised more than 1 year past the due or extended date: only full advance or irrevocable LC (caps the advice) | same | 2026-12-29 |
| Same, reg. 10(1) | Advance and realisation go through the same AD bank (safeguard text) | same | 2026-12-29 |
| Same, Second Amendment, 2 Nov 2026 | Services EDF treated as filed in the cases it names; the tool demands no EDF and says so for services | same | 2026-12-29 |
| Exports before 1 Oct 2026 | 9 months (to 13 Nov 2025 and 5 Jun to 30 Sep 2026); 15 months (14 Nov 2025 to 4 Jun 2026); **secondary sources only**, marked as such in the UI; no INR period held | https://www.xflowpay.com/blog/realisation-and-repatriation-of-export-proceeds, https://www.corplawupdates.in/updates/fema-export-realisation-period-9-months-first-amendment-2026 | 2026-12-22 (law check) |
| ICC UCP 600 (2007 revision), arts. 3, 6(d)(i), 7, 8, 14(c) | Irrevocable by default; an LC must state an expiry; issuing and confirming bank undertakings; 21-day default presentation period, never after expiry | https://library.iccwbo.org/content/tfb/RULES/tfb-ucp600-rules.htm | 2026-12-29 |
| OECD country risk classification (0–7; high income OECD and euro area not classified) | The scale the country table uses. **No ratings shipped**: the user enters each with its source and date | https://oecd.org/en/topics/country-risk-classification | 2026-12-29 |
| ECGC cover, premium, waiting periods | **Not held.** User types the cover percentage and buyer limit from their own policy | https://www.ecgc.in | not verified |
| BSP Manual of Regulations on Foreign Exchange Transactions (PH) | **Not checked.** The UI says so on every Philippine assessment | https://www.bsp.gov.ph | could not confirm the current text |

The tool's own convention, editable under Policy & rules and never presented as a rule: the method limit for each country rating (0–1 open account, 2–3 D/A, 4 D/P, 5–6 confirmed LC, 7 advance, unrated confirmed LC); 3 on-time orders before a buyer counts as established; a 30% part advance for made-to-order goods or a first order; ratings flagged after 180 days; the buyer-record limits; and treating a buyer-issued LC document as a deal-stopper.

## How it could mislead you, and what it does about it

1. **An unrated, stale or mistyped country reads as safe.** A country not in your table, or with no rating, is judged by your policy's "unrated" limit (confirmed LC by default) and flagged loudly. Ratings older than 180 days are flagged. A duplicate name under another code is refused, and look-alikes (Niger and Nigeria, UAE and United Arab Emirates) are shown when you save.
2. **Terms that breach FEMA.** The tenor is checked against the dated realisation table, and 15 or 18 months is never used from 1 Oct 2026. Regulation 13 caps the advice. A blank answer to the regulation 13 question is refused.
3. **An LC you cannot comply with.** The shipment date, the presentation deadline (the earlier of the period and the expiry) and buyer-issued documents are checked. A margin of 3 days or less is warned about.
4. **Exposure understated.** What the buyer already owes is added to this order. Insurance counts only up to the approved limit, times your cover percentage, rounded down. Amounts are integer minor units with ISO 4217 decimals. A comma that is not a thousands separator (`1,5`, `80,50`, `1,00,00`) is refused, not stripped.
5. **A bare verdict.** Every limit and finding carries its basis, and law carries its source URL. The policy is labelled as convention. Saved memos keep their own copy of the rating and policy, and changing a rating names the memos judged on the old one.
6. **A blank read as "no".** Every yes/no question starts unanswered, and the engine refuses a deal until each is answered. All problems are listed at once.

## Install and run

Go 1.25 or later, standard library only.

```sh
go run . -addr 127.0.0.1:8080 -data ./export-payment-terms-buyer-risk-advisor-data.json
# open http://127.0.0.1:8080
go test ./...
```

The data file holds your country table, policy and saved memos, including buyer names, order values and what buyers owe. It is written atomically with permissions `0600`, so only your user account (and an administrator of the machine) can read it. A file that is empty or damaged is refused at start-up, never opened as empty. The tool makes no outbound network connection.

## Scope and accuracy: what it does not do

- It ships **no country ratings, no ECGC figures and no BSP rules**. Those are yours to enter or to check with your bank.
- It does not screen buyers against sanctions lists (see the Denied-Party & Sanctions Screener), check LC documents for discrepancies (see the LC Discrepancy Pre-Checker), or track realisation after shipment (see Export Proceeds Radar).
- All amounts in one deal are in the invoice currency. It does no currency conversion, so type "the most you could lose" in that currency too.
- The advice is a decision aid built from your inputs and an editable convention. It is not credit, legal or foreign-exchange advice, and it does not make any deal compliant with FEMA, UCP 600 or anything else.

MIT licensed.
