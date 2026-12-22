# Export-of-Services GST &amp; LUT Helper

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/), free open-source tools for micro and small businesses in India and the Philippines.

**Explainer:** https://sreenivas-sadhu-prabhakara.github.io/export-services-gst-lut-helper/

## What it does

For an Indian agency, studio, consultancy or freelancer invoicing clients abroad. Zero-rating is not a reward for having a foreign client: an export of service has five conditions, two realisation deadlines that run from the invoice date, and an undertaking that has to be furnished before the invoice. This tool keeps all three in one register.

- **The section 2(6) test, per invoice.** Six questions with the provision behind each — including the two that catch service businesses, the **intermediary** question (decisive for supplies before 30 March 2026) and whether the service was **performed in India**. Your answers are kept with the invoice, and the tool will not call a supply an export while any of them is unanswered.
- **A FIRC-to-invoice matcher, many to many.** One wire across four invoices, one invoice across three wires. Every mapping is checked: same currency, never more than is left of the receipt, never more than is left of the invoice. The tool proposes a spread — the remitter's own invoices first, then whichever deadline falls earliest — and you correct it before it is saved.
- **Two clocks on every invoice.** The **rule 96A** period (tax and interest if the payment does not arrive) and the **FEMA** realisation period your AD bank works to, each picked by the invoice date. Both editable per invoice, with a field for an extension from the bank and one for a further period from the Commissioner, and the board counts down to whichever comes first.
- **The monthly export declaration.** For invoices from 1 October 2026, which months need an Export Declaration Form, by when, and who is excused.
- **LUT cover by filing date, not by year.** An invoice raised before this year's undertaking was furnished is flagged as not covered, with the count on the board. March reminders for next year's.
- **The zero-rated reporting worksheet.** **GSTR-1 Table 6A** invoice by invoice and **GSTR-3B Table 3.1(b)** in total, built from the same rows so they cannot drift, split by route, with any invoice that fails the section 2(6) test listed separately rather than quietly included.
- **What it would cost.** Tax on the unrealised part of an invoice past the rule 96A date, with interest from the day it fell due, at your own rates.
- **Exposure per currency.** Invoiced, received, outstanding, overdue, unmapped receipts — one row per currency, never a total across them.

It is a single Go binary with an embedded local web interface and one JSON data file. Standard library only, no outbound network call of any kind, and it files nothing.

## Who it's for

Indian businesses that invoice clients abroad for **services**: design and development studios, marketing and content agencies, consultants, architects and engineers, professionals with overseas clients, back-office providers, and registered freelancers. The ones without a tax department.

For **goods** exports — shipping bills, port codes, EDPMS, eBRC — use the sibling tool `export-proceeds-radar-edpms-ebrc` instead.

## The named rules it implements

| Rule | What the tool does with it |
|---|---|
| **IGST Act, 2017, section 2(6)** — the five conditions of an export of services | The test, per invoice. Four are asked; the fourth condition (payment in convertible foreign exchange, or in rupees wherever permitted by the RBI) is answered by the remittance register. No verdict of "export" while any is unanswered. |
| **IGST Act, 2017, section 2(13)** with **section 13(8)(b)** — intermediary | Asked as its own question, and decided by the date of the supply (the invoice date stands in for it). **Before 30 March 2026** the place of supply is the location of the supplier, so answer yes and the third condition fails, however foreign the client is. **From 30 March 2026** section 13(8)(b) is gone (Finance Act, 2026, section 157), the general rule in section 13(2) applies, and either answer will do. [Grant Thornton](https://www.grantthornton.in/en/insights/articles/gst-on-intermediary-services/), read 22 December 2026. |
| **IGST Act, 2017, section 13(3)** — services performed on goods made available, or requiring physical presence | Asked as its own question, for testing, repair, job work and services delivered in person. |
| **Explanation 1 to section 8** — establishments of a distinct person | Condition (v): a branch invoicing its own head office abroad is caught. |
| **IGST Act, 2017, section 16** — export of services is a zero-rated supply, with or without payment of integrated tax | The two routes an invoice can be on, reported separately in the worksheet. |
| **CGST Rules, 2017, rule 96A** — bond or LUT in FORM GST RFD-11, furnished *prior to export*; tax with interest if a service payment does not arrive in time, payable within 15 days after | Cover starts on the filing date, not 1 April. For an invoice **from 10 July 2024** the limit is one year or the FEMA period with any extension, **whichever is later** (Notification No. 12/2024 – Central Tax); before that, one year. A further period allowed by the Commissioner replaces it. The 12 months and the 15 days are **editable parameters — check current rules**. [Rule text, CBIC](https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/rules/cgst_rules/active/chapter10/rule96a_v1.00.html). |
| **Notification No. 37/2017 – Central Tax, 4 October 2017** — LUT in place of a bond; valid for the financial year it is tendered in; not available to a person prosecuted where tax evaded exceeds ₹250 lakh | The annual cycle, the March reminders, and an eligibility item on the filing checklist. *Check current rules.* |
| **CGST Act, 2017, section 50(1)** — interest on tax not paid | Prices the exposure when rule 96A bites. The 18% is the notified rate and is an **editable parameter — check current rules**. |
| **CGST Rules, 2017, rule 34(2)** — rate of exchange for a service, per GAAP on the date of the time of supply | Why the tool holds **no exchange rate**: you type the rupee value from the invoice as raised. |
| **CGST Rules, 2017, rule 46** — the export invoice endorsement | A checklist item: set the year's invoice wording. *Check the current wording.* |
| **Foreign Exchange Management (Export and Import of Goods and Services) Regulations, 2026** (FEMA 23(R)/2026-RB), regulation 5(1), in force 1 October 2026 | The second clock, for invoices **from 1 October 2026: 9 months, or 12 if invoiced or settled in rupees**. The bank can extend it, and the invoice has a field for that date. [RBI notification](https://www.rbi.org.in/scripts/BS_FemaNotifications.aspx?Id=13277), as amended 22 September and 2 November 2026. |
| **Foreign Exchange Management (Export of Goods and Services) Regulations, 2015**, for invoices before 1 October 2026 | 9 months up to 13 November 2025; 15 months from 14 November 2025 to 4 June 2026; 9 months from 5 June to 30 September 2026. **These bands come from a [secondary source](https://www.xflowpay.com/blog/realisation-and-repatriation-of-export-proceeds), not from the RBI**, and the RBI has not said what an invoice of the 15-month window keeps. The tool marks those invoices "not confirmed" and shows the 9-month date too, until you enter the period your AD bank confirms. |
| **Export Declaration Form for services**, regulation 3 of the 2026 Regulations, for invoices from 1 October 2026 | A line per month on the board: due 30 days after the end of the invoice month, one form for the whole month. Counts as filed once the bank has the receipt details, for a resident individual, and for others where the receipt is not above ₹10 lakh. For services other than software it may be filed up to the day of payment; software is defined widely (regulation 2(1)(e)): designs, drawings, databases, audio, video and any information not sent on a physical medium. You mark a month as dealt with; the tool files nothing. [RBI notification](https://www.rbi.org.in/scripts/BS_FemaNotifications.aspx?Id=13277). |
| **FORM GSTR-1, Table 6A** and **FORM GSTR-3B, Table 3.1(b)** | The worksheet, built once and totalled for both. A service export has no shipping bill or port code, but from October 2026 it does need the declaration above. *Check the current format.* |

Tool conventions, labelled as such and not law: the apportionment of a rule 96A liability by the unrealised share of the invoice; 365 days for apportioning annual interest; chase at 90 days and red at 30 before the earliest deadline; LUT reminder 31 days before 31 March, red at 7; bank charges deducted abroad counted towards realisation.

## Install and run

Go 1.25 or later, standard library only.

```sh
git clone https://github.com/Sreenivas-Sadhu-Prabhakara/export-services-gst-lut-helper
cd export-services-gst-lut-helper

go build -o export-services-gst-lut-helper .
./export-services-gst-lut-helper                 # http://127.0.0.1:8080/

# or run it from the source directory
go run .

# a different port or data file
./export-services-gst-lut-helper -addr 127.0.0.1:8139 -data ~/exports.json

# the tests
gofmt -l . && go vet ./... && go test ./...
```

It binds to the loopback address, so it is not reachable from your network unless you deliberately change `-addr`.

Start under **Data &amp; settings**: your registration, then the periods and rates — every one labelled *check current rules*. Then record the Letter of Undertaking for the year **with the date it was furnished**, and paste or type your invoices.

## Scope and accuracy — what it does NOT do

- **It files nothing and is connected to nothing.** No GST portal, no DGFT, no RBI, no bank. No account, no telemetry, no update check, no third-party script or font. Your data is one JSON file on your own machine, written owner-only and written atomically.
- **It asserts no GST rate for any service.** There is no service-rate table in this tool. The rate on your supply follows your own classification; the only rate used is the one you type on the invoice. With no rate recorded, the tool says so rather than guessing.
- **It does not decide whether you are an intermediary**, where a recipient is located, or what your contract says. It asks, records your answer next to the invoice, and shows the provision behind the question.
- **It does not handle refunds.** Claiming a refund of unutilised input tax credit, or of integrated tax paid on exports, is a separate filing with its own forms, time limits and arithmetic. Out of scope, deliberately.
- **It does not build the RFD-11 submission pack** — witnesses, the undertakings in plain language, the portal walkthrough, the GSTIN check character. The sibling tool `lut-autopilot-annual-rfd-11-pack` does that, and two tools holding the same form would be two tools to keep current. This one watches the year and keeps the filing checklist.
- **It does not do goods.** No shipping bills, no port codes, no EDPMS. See `export-proceeds-radar-edpms-ebrc`.
- **It converts nothing between currencies** and holds no exchange rate. Two currencies are never added together.
- **It knows only what you typed in.** An invoice you did not add cannot appear, a receipt you did not map counts as not received, and a date typed wrongly stays wrong.
- **Every period, rate and threshold is a default, not a fact about today.** A realisation period is set by the RBI and has been changed; an interest rate is notified and can be renotified; a return table is renumbered. Confirm them with your tax adviser and your AD bank.

## If you used it before 22 December 2026

The earlier version saved one FEMA period, 9 months, for every invoice. Your data file opens as it was and your saved 9 months still applies. The board and the settings say that it is out of date, name the unpaid invoices whose dates would move, and change it when you press **Go by invoice date instead**. Two answers change without a click, because the law did: an intermediary's invoice dated 30 March 2026 or later is no longer called "not an export" (and joins Table 6A), and rule 96A follows the FEMA date when you had entered a longer one on an invoice from 10 July 2024. A longer period saved for **every** invoice moves rule 96A only as far as the dated periods allow, and the same notice names the invoices it does not fit.

This is a working aid, not legal or tax advice.

## Licence

MIT. See [LICENSE](LICENSE).
