# PEZA/BOI Incentive & Compliance Tracker

Part of **Open MSME**, free and open-source software for micro and small businesses in India and the Philippines.

## What it does

A registered export enterprise keeps its incentives only while it keeps up its export share and files its reports. This tool keeps three things in one local file:

1. **Incentive periods.** You type each income tax holiday (ITH), special corporate income tax (SCIT) or Enhanced Deductions Regime (EDR) period from the certificate of entitlement, per registered project. The tool shows which regime applies on any date and how many days it has left. It warns inside the reminder window and flags two regimes that overlap, a gap between them, and a project typed two ways ("Project A" / "project-a"). Agencies are PEZA, BOI or another IPA. It also keeps a list of DTI Export Marketing Bureau certificates and the dates each one covers.
2. **Export sales share, by calendar year.** You enter export sales and domestic sales month by month, in pesos, once each month has ended (a running month is refused, so a part-month figure can never count as the whole month). The share is export ÷ (export + domestic). It is compared with the threshold exactly (`export × 10000 ≥ threshold_bp × total`, using big integers) and shown rounded **down** to 0.01%, so 69.996% shows as 69.99% and counts as below. The year card also gives the domestic sales still possible before the share drops below the threshold, or the extra export needed to reach it.
   - A year counts as **final** only once all twelve months are entered **and** the year is over. Before that it is labelled "year to date", and it never says "met".
   - A final shortfall in year Y is reported against **year Y+1**: under Sec. 295(D), duty-free and VAT-free importation and 0% VAT on local purchases are lost in that year. The overview also shows whether a DTI-EMB certificate on record covers the date.
3. **Periodic reports with checklists.** You set up each report (PEZA, BOI, another IPA, or the BIR): its frequency (monthly, quarterly, six-monthly, annual, or once), when its first period starts, and its due rule. The due rule is either N days after the period ends, or day D of the month M months after it (day 31 means the last day of that month). You also record where the deadline comes from. Every period gets:
   - a checklist to tick;
   - a filing record (date and acknowledgement);
   - a status: upcoming, due soon, overdue, filed, or filed late.

   For reports marked as an IPA filing requirement, the overview lists the missed and late ones in due-date order beside the Sec. 308 schedule.

The overview, for any as-of date, can be printed. It is stamped **DRAFT** until the operator has confirmed every statutory figure.

## Who it's for

Small PEZA- and BOI-registered export enterprises in the Philippines, and the bookkeepers who look after their compliance.

## The named rules it implements

| Rule | Used for | Source | Checked |
|---|---|---|---|
| RA 12066 (CREATE MORE), NIRC Sec. 295(D): a registered export enterprise whose export sales fall below 70% of total annual production is disqualified from the duty exemption on importation (Sec. 294(D)), and from the VAT exemption on importation and VAT zero-rating on local purchases (Sec. 294(E)), "in the immediately succeeding year" | the 70% threshold (`export_share_bp` = 7000) and the year-after consequence | https://lawphil.net/statutes/repacts/ra2024/ra_12066_2024.html | text read 2026-12-29; law check 2026-12-22 |
| RA 12066, NIRC Sec. 106(A)(2)(a)(3): 0% VAT on local purchases needs export sales of at least 70% of the preceding year's total annual production, with DTI Export Marketing Bureau certification | the benefit status is judged from the previous year; the DTI-EMB certificate check | same | read 2026-12-29; law check 2026-12-22 (RMC 37-2025 / 96-2026 per law check) |
| RA 12066, NIRC Sec. 308: failing IPA filing and reportorial requirements brings a fine of PHP 100,000 for the first violation, PHP 500,000 for the second, and cancellation of the registration for the third | the missed-report list | same | read 2026-12-29; law check 2026-12-22 |
| RA 12066, NIRC Sec. 294(B): SCIT at 5% of gross income earned, in lieu of all national and local taxes | shown as a reference figure; nothing is computed with it | same | read 2026-12-29 |
| RA 12066, NIRC Secs. 27(A) and 28(A)(1): 20% income tax under the Enhanced Deductions Regime | reference figure only | same | read 2026-12-29 |
| RA 12066, NIRC Sec. 294(F): local tax of not more than 2% of gross income, not imposed on RBEs under SCIT | reference figure only | same | read 2026-12-29 |
| RA 12066, NIRC Secs. 296 and 296-A: ITH of 4 to 7 years followed by SCIT or EDR, for 10 years when IPA-approved (Sec. 296) or 20 years when FIRB-approved (Sec. 296-A) | **not built in**: the operator types the periods from the certificate | same | read 2026-12-29 |
| RMC 105-2026: a summary report for enterprises claiming enhanced deductions, first due for taxable years ending on or after 31 December 2026 | a reminder shown on a project currently under EDR; the report and its due date are for the operator to set up | https://www.aureadalaw.com/post/bir-rmc-no-105-2026-enhanced-deductions-regime-rules-for-rbes-under-dof-order-026-2026 | law check 2026-12-22 (secondary source; the RMC itself was not read) |
| PEZA and BOI periodic reports: names, forms, due dates | **not built in**: not settled from any source in this build, so every report is set up by the operator, who must name where its deadline comes from | — | **not settled: check your registration terms and the agency's circulars** |

All figures are in one file, `internal/incentive/params.go`, and each can be changed under **Rules & settings**. A changed value is logged in an append-only list and loses its confirmation. The overview and its printout say DRAFT until every statutory figure is confirmed. The reminder window (30 days by default) is the tool's own setting, not a rule.

**This tool's own working methods** (not taken from any rule):

- The base of the share is export plus domestic **sales**, as typed. The law's base is "total annual production"; if your agency measures it differently, the result will differ.
- A year is judged on calendar months, January to December.
- A report filed after its due date is counted with the missed ones. Whether the IPA treats a late filing as a violation, and how it counts violations, is for the IPA to decide.
- A due date is not moved for weekends or holidays.

## Install and run

```sh
go build
./peza-boi-incentive-compliance-tracker -addr 127.0.0.1:8080 -data ./tracker-data.json
```

Open http://127.0.0.1:8080. You need Go 1.25 or later; the tool uses the standard library only. Tests: `go test ./...`.

**Your data.** Everything is in the one JSON file named by `-data`, written atomically with permissions 0600. Only your user account can read it, plus anyone with administrator access to the machine. It holds sales figures, registration references and filing acknowledgements. The tool makes no network call and logs no data.

At start-up it refuses a damaged file rather than opening it as empty. That covers an empty file, a cut-off file, and a file without this tool's format tag (`{}`, `null`, or another program's file). The server accepts only loopback host names, and every write must be sent as JSON, so a page on another website cannot write to it.

## Scope and accuracy: what it does NOT do

- It does not file anything, compute any tax, or decide entitlement or eligibility, and it does not make an enterprise compliant. Every answer comes from what is typed into it.
- It has **no built-in PEZA, BOI or BIR report list or deadline**. A report you have not set up is not checked, and the overview says so instead of reporting "nothing due".
- It does not work out the length of an incentive period (Sec. 296 depends on tier, location and approving body), and it does not check periods against that section.
- Income-tax incentives are not judged against the export share: the text read ties the 70% rule to the duty and VAT benefits (Sec. 295(D)).
- It handles pesos only. Convert foreign-currency sales before typing them.
- The DTI-EMB certificate check only asks whether a certificate covering the date is recorded. It does not check what the certificate certifies.
- Sales figures and filings are append-only, and corrections are new entries. Incentive periods, certificates and report set-ups are master data that can be edited. A report with filings can neither be deleted nor have its frequency or first period changed: you end it and set up a new one. If you change a due rule, past filings stay judged against the due date in force when they were recorded, and the tool says which ones are affected.
- Everything is in one file on one machine. Nothing syncs between devices.

For proving zero-rated export sales and claiming the VAT refund, see the sibling tool *PH Export-Sales VAT Zero-Rating Substantiation & Refund Pack* (MSME-655) in the Open MSME catalog.

MIT licence.
