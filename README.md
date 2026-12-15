# Export-of-Services GST &amp; LUT Helper

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/), free open-source tools for micro and small businesses in India and the Philippines.

**Explainer:** https://sreenivas-sadhu-prabhakara.github.io/export-services-gst-lut-helper/

## What it does

For an Indian agency, studio, consultancy or freelancer invoicing clients abroad. Zero-rating is not a reward for having a foreign client: an export of service has five conditions, two realisation deadlines that run from the invoice date at different lengths, and an undertaking that has to be furnished before the invoice. This tool keeps all three in one register.

- **The section 2(6) test, per invoice.** Six questions with the provision behind each — including the two that catch service businesses, the **intermediary** question and whether the service was **performed in India**. Your answers are kept with the invoice, and the tool will not call a supply an export while any of them is unanswered.
- **A FIRC-to-invoice matcher, many to many.** One wire across four invoices, one invoice across three wires. Every mapping is checked: same currency, never more than is left of the receipt, never more than is left of the invoice. The tool proposes a spread — the remitter's own invoices first, then whichever deadline falls earliest — and you correct it before it is saved.
- **Two clocks on every invoice.** The **rule 96A** year (tax and interest if the payment does not arrive) and the **FEMA** realisation period your AD bank works to. Both editable per invoice, with a field for a further period actually allowed, and the board counts down to whichever comes first.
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
| **IGST Act, 2017, section 2(13)** with **section 13(8)(b)** — intermediary; place of supply is the location of the supplier | Asked as its own question. Answer yes and the third condition fails, however foreign the client is. The tool records your answer; the line turns on the contract and has been litigated. |
| **IGST Act, 2017, section 13(3)** — services performed on goods made available, or requiring physical presence | Asked as its own question, for testing, repair, job work and services delivered in person. |
| **Explanation 1 to section 8** — establishments of a distinct person | Condition (v): a branch invoicing its own head office abroad is caught. |
| **IGST Act, 2017, section 16** — export of services is a zero-rated supply, with or without payment of integrated tax | The two routes an invoice can be on, reported separately in the worksheet. |
| **CGST Rules, 2017, rule 96A** — bond or LUT in FORM GST RFD-11, furnished *prior to export*; tax with interest if a service payment is not received within one year of the invoice, payable within 15 days after | Cover starts on the filing date, not 1 April. The 12-month period and the 15 days are **editable parameters — check current rules**, with a per-invoice override for a further period allowed by the Commissioner. |
| **Notification No. 37/2017 – Central Tax, 4 October 2017** — LUT in place of a bond; valid for the financial year it is tendered in; not available to a person prosecuted where tax evaded exceeds ₹250 lakh | The annual cycle, the March reminders, and an eligibility item on the filing checklist. *Check current rules.* |
| **CGST Act, 2017, section 50(1)** — interest on tax not paid | Prices the exposure when rule 96A bites. The 18% is the notified rate and is an **editable parameter — check current rules**. |
| **CGST Rules, 2017, rule 34(2)** — rate of exchange for a service, per GAAP on the date of the time of supply | Why the tool holds **no exchange rate**: you type the rupee value from the invoice as raised. |
| **CGST Rules, 2017, rule 46** — the export invoice endorsement | A checklist item: set the year's invoice wording. *Check the current wording.* |
| **FEMA, 1999** and the **Foreign Exchange Management (Export of Goods and Services) Regulations, 2015** — realisation and repatriation within the period the RBI prescribes | The second clock. **Default 9 months from the invoice date, editable per registration and per invoice — check current rules with your AD bank.** The RBI has changed this period before (fifteen months for exports made up to 31 July 2020) and it can differ by exporter. |
| **FORM GSTR-1, Table 6A** and **FORM GSTR-3B, Table 3.1(b)** | The worksheet, built once and totalled for both. A service export has no shipping bill or port code. *Check the current format.* |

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

This is a working aid, not legal or tax advice.

## Licence

MIT. See [LICENSE](LICENSE).
