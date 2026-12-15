# Xero "Demo Company (US)" capture

Figures Xero itself printed for the Demo Company (US) organisation, captured
2026-12-15. `reports_xero_us_parity_integration_test.go` loads the ledger into an
organisation of its own and asserts that goXero's reports return the same numbers.

| File | Source in Xero |
|---|---|
| `chart.csv` | Accounting → Chart of accounts → Export (UTF-8) |
| `journal.csv` | Reporting → Journal Report, 1 Jan 2020 – 31 Dec 2026, exported to Excel. Columns: date, journal id, account code, debit, credit, and the id of the journal this one reverses |
| `expected.json` | Trial Balance (31 Dec 2025, 30 Jun 2026, 31 Dec 2026), Profit and Loss (1 Jan – 15 Dec 2026, 1 Jul – 30 Sep 2026), Balance Sheet (31 Dec, 30 Nov, 31 Oct 2026), Bank Summary (Dec 2026, full 2026), Aged Receivables / Payables Summary (31 Dec 2026), Executive Summary (Dec 2026; the GL-derived figures are inlined in `reports_xero_us_exec_summary_integration_test.go`), all exported to Excel |

The journal holds only general-ledger postings. Reports that need invoices and
payments (Aged Receivables / Payables, Cash Summary, Sales Tax) are recorded in
`expected.json` where captured but are not yet asserted.

Xero US labels its Profit and Loss sections differently from Xero Global
("Operating Expenses" / "Net Income"); only the figures are compared.
