# Xero parity gap analysis

Real Xero (Demo Company (US), navigation and report catalogue captured from the live UI on
2026-12-15) against goXero at commit `5195da4` (`main`). Read-only inventory: no code was changed.

## Method and legend

Every goXero claim cites a file. Path shorthand: `W/` = `web/src/routes/app/`,
`R:nnn` = line in `internal/router/router.go`, `H/` = `internal/handlers/`,
`P/` = `internal/repository/`. "ComingSoon" = the route renders
`web/src/lib/components/ComingSoon.svelte` (an "Under development" card, no API call).

| Mark | Meaning |
|---|---|
| DONE | UI and API both exist and cover the Xero feature |
| API-ONLY | route registered in the router, no web page calls it |
| UI-ONLY | web page exists, no backing endpoint |
| PARTIAL | exists, but something named in the row is missing |
| MISSING | not found; the search that found nothing is given |

"No web page calls it" was checked with `grep -rlF "<path>" web/src` (no match outside
`web/src/lib/api.ts` unless stated). Navigation source: `web/src/lib/components/TopNav.svelte`
(sections Home, Sales, Purchases, Reporting, Accounting, Tax, Contacts only).

Existing report-verification work is linked, not repeated: `docs/reports-verification.md`,
`docs/xero-aged-parity.md`, `docs/reports-xero-parity-summary.md`, `docs/cash-summary-xero-rule.md`.

## 1. Home

| Xero | Mark | goXero evidence / gap |
|---|---|---|
| Business overview: bank account cards, Invoices owed to you, Bills to pay, Tasks, Recent invoice payments | PARTIAL | All five widgets exist (`web/src/lib/components/DashboardHomeGrid.svelte`: `bills-pay`, `tasks`, `recent-payments`, `invoices-owed`, bank widgets via `parseBankWidgetId`; plus net-profit, cash-in-out, expenses-review, CoA watchlist). Figures are computed client-side from capped lists: first 200 invoices per type and first 500 bank transactions (`W/+page.svelte:127-130`), so totals are wrong beyond those caps. No dedicated aggregate endpoint. |

## 2. Sales

| Xero | Mark | goXero evidence / gap |
|---|---|---|
| Sales overview | DONE | `W/sales/+page.svelte` reads `GET /reports/invoice-summary` (`R:376`, `H/invoice.go` `Summary`) and recent invoices. |
| Invoices | PARTIAL | List, new, detail with approve/void/record payment, bulk email/delete/print: `W/invoices/+page.svelte`, `W/invoices/new/+page.svelte`, `W/invoices/[id]/+page.svelte`; API `R:180-188`. Missing: edit of an existing invoice (`invoiceApi.update` has no caller under `W/`), Import and Export (disabled, `W/invoices/+page.svelte:307-308`), credit notes (see section 10). `POST /invoices/:id/email` only writes a history record and sends nothing (`H/invoice.go:260-278`). |
| Online payments | MISSING | Nav item points at `W/payments/+page.svelte`, a plain list of recorded payments (`paymentApi.list`). No gateway: `grep -rliE "stripe\|paypal\|payment_gateway" internal` finds nothing (one hit in `migrations/fixtures/`, demo data). `GET /invoices/:id/online-invoice` returns a synthesised URL, there is no payment portal (`H/invoice.go:285-295`). Payment void (`R:262`) has no UI caller. |
| Quotes | PARTIAL | List and detail only: `W/sales/quotes/+page.svelte`, `W/sales/quotes/[id]/+page.svelte` (read-only). "New quote" is ComingSoon (`W/sales/quotes/new/+page.svelte`); `quoteApi.create` (`web/src/lib/api.ts:746`) has no caller. API full CRUD `R:230-235`. |
| Products and services | PARTIAL | List + create modal: `W/items/+page.svelte:15,24`. No edit or delete UI; API has PUT and DELETE (`R:173-178`). Inventory fields exist on the model (`internal/models/item.go:16-20`) but no inventory report (section 10). |
| Customers | PARTIAL | See section 6. |
| Sales settings | PARTIAL | Hub row "Invoice settings" links to `W/settings/organisation/+page.svelte`; "Online payments" is flagged under development (`W/settings/+page.svelte`). Branding themes: API-ONLY (`R:247-248`, no web caller). |
| Repeating invoices (Xero Sales area) | API-ONLY | `R:278-281`; no web reference. |

## 3. Purchases

| Xero | Mark | goXero evidence / gap |
|---|---|---|
| Purchases overview | DONE | `W/purchases/+page.svelte` (ACCPAY list, awaiting payment). |
| Bills | PARTIAL | Reuses the invoice screens: `W/purchases/bills/+page.svelte` redirects to `/app/invoices?type=ACCPAY`, `W/invoices/new/+page.svelte` supports `ACCPAY`. Same gaps as Invoices (no edit). |
| Online bill payments | MISSING | Nav link `/app/payments?type=ACCPAY` (`TopNav.svelte:37`) lands on the same payments list; the page never reads `type` (`W/payments/+page.svelte:14`). No payment service in `internal/`. Settings hub rows "Online bill payments", "Peer invoicing" are under development. |
| Purchase orders | API-ONLY | `W/purchases/orders/+page.svelte` and `.../new` are ComingSoon; API `R:237-242`. |
| Cheques | MISSING | `W/purchases/cheques/+page.svelte` is ComingSoon. `grep -rli cheque internal` hits only statement-line `ChequeNumber` (`internal/models/bank_statement.go:66`); no cheque entity, no printing. |
| Expenses | API-ONLY | Receipts `R:295-298`, expense claims `R:300-303`, employees `R:288-293`. `grep -rlE "receipts\|expense-claims\|employees" web/src` hits only `CreateOrganisationModal.svelte` and `reports-catalog.ts` text. Expense claims do feed Aged Payables (`P/report.go` `AgedExpenseClaims`). |
| Suppliers | PARTIAL | See section 6. |
| Purchases settings | MISSING | Rows "Check styles", "Online bill payments", "Peer invoicing" all `wip` (`W/settings/+page.svelte`). |

## 4. Accounting

| Xero | Mark | goXero evidence / gap |
|---|---|---|
| Banking > Bank accounts | DONE | `W/accounting/bank-accounts/+page.svelte`, `[id]/+page.svelte` (reconcile, match, create, transfer, adjustment, comments, rules, periods), `[id]/import`, `new`, `new/manual`; API `R:308-356` (statement lines, imports, reconcile periods, feeds). Bank feeds: `W/bank-feeds/+page.svelte`, `internal/bankfeed/` (Plaid; see `docs/bank-accounts-page-parity.md`). |
| Banking > Bank rules | DONE | `W/accounting/bank-rules/` (list, new, `[id]`); API `R:210-218`; `H/bank_rule_integration_test.go`. |
| Documents | DONE | `W/files/+page.svelte` (Inbox/Archive, upload, move, delete); API `R:359-362`, 25 MiB cap in `H/org_files.go`. Reachable from the organisation menu only (`TopNav.svelte:288`), not the Accounting menu. |
| Chart of accounts | DONE | `W/accounts/+page.svelte` (create, edit, archive, import standard chart `:201-208`); API `R:140-148`. |
| Fixed assets | MISSING | `W/accounting/fixed-assets/+page.svelte` is ComingSoon. `grep -rliE "fixed_asset\|depreciation" internal migrations` hits chart-of-accounts seeds and `P/form1120.go` only; no register table, no depreciation engine. The 4-asset capture `migrations/data/xero/fixed-assets.csv` is explicitly not imported (`docs/xero-import-00024.md:513`). |
| Manual journals | PARTIAL | Read-only list (`W/accounting/manual-journals/+page.svelte`: date, narration, status). No create/view/void UI although API has POST/GET/DELETE (`R:220-223`); no PUT. |
| Find and recode | MISSING | ComingSoon (`W/accounting/find-and-recode/+page.svelte`); `grep -rli recode internal` finds nothing. |
| Assurance dashboard | MISSING | ComingSoon (`W/accounting/assurance/+page.svelte`); `grep -rli assurance internal` finds nothing. |
| History and notes | API-ONLY | Page is ComingSoon (`W/accounting/history-and-notes/+page.svelte`). Polymorphic `GET/PUT /:subject/:id/history` and attachments exist (`R:365-372`, `H/attachment.go`); no web caller. |
| Accounting settings | PARTIAL | Conversion balances: DONE (`W/settings/conversion-balances/+page.svelte`, `R:227-228`). Financial settings: UI-ONLY and not persisted, `save()` only shows an alert (`W/settings/financial/+page.svelte:80-90`) although `PUT /organisation` exists (`R:138`). Tracking categories row is `wip`; API-ONLY (`R:250-257`). |

## 5. Tax

| Xero | Mark | goXero evidence / gap |
|---|---|---|
| Sales tax | DONE | `W/tax/sales-tax/+page.svelte` redirects to `W/reports/sales-tax/+page.svelte`, which fetches `/api/v1/reports/bas` (`:6`); API `R:392-393`. Accuracy: see section 13. |
| 1099 | MISSING | `W/tax/1099/+page.svelte` is ComingSoon; `grep -rl 1099 internal migrations` finds nothing. |
| Tax settings | PARTIAL | Tax rates CRUD is API-ONLY (`R:150-155`; the UI only reads rates: `web/src/lib/components/BankRuleForm.svelte:128`, `W/accounting/bank-accounts/[id]/+page.svelte:564`). Hub row "Tax rates" links to the financial page, which has no rate editor. "Auto sales tax", "Registered states" are `wip`. |
| (extra) Form 1120 workpaper | DONE | Not in Xero's menu: `W/reports/form-1120/+page.svelte`, `R:398,404`, `H/report_form1120.go`. |

## 6. Contacts

| Xero | Mark | goXero evidence / gap |
|---|---|---|
| All contacts, Customers, Suppliers | PARTIAL | `W/contacts/+page.svelte` has type tabs, search, create modal (`:33,44`). No edit, archive or detail page (`contactApi.update` has no caller); API supports PUT and archive (`R:157-162`). |
| Groups | API-ONLY | `R:164-171`; `grep -rlF "contact-groups" web/src` finds nothing. |
| Contacts settings | MISSING | Only "Custom contact links", marked `wip` (`W/settings/+page.svelte`). |

## 7. Projects

| Xero | Mark | goXero evidence / gap |
|---|---|---|
| All projects, Time entries, Staff time overview, Projects settings | MISSING | No nav entry (`TopNav.svelte`), no route under `W/`, no table or handler: `grep -rliE "timesheet\|time_entr\|projects_" internal migrations web/src` finds only report-catalogue labels. Only the settings row "Staff permissions" exists, flagged `wip`. |

## 8. Reporting menu

| Xero | Mark | goXero evidence / gap |
|---|---|---|
| All reports | DONE | `W/reports/+page.svelte`, catalogue `web/src/lib/reports-catalog.ts`; index `GET /reports` (`R:375`, `H/report.go` `ReportsList`, 17 entries). |
| Favourites | DONE | `web/src/lib/reports-favourites.svelte.ts`; shown in the Reporting dropdown (`TopNav.svelte:44-70`). |
| Short-term cash flow | MISSING | ComingSoon (`W/reports/short-term-cash-flow/+page.svelte`); no forecast code (`grep -rliE "forecast\|short-term" internal` empty). |
| Business snapshot | MISSING | ComingSoon (`W/reports/business-snapshot/+page.svelte`); no endpoint. |
| Reporting settings | MISSING | `grep -rli "reporting settings" web/src internal` finds nothing. |
| (extra stubs) health, visualisations | MISSING | ComingSoon (`W/reports/health`, `W/reports/visualisations`). `W/reports/dashboards` redirects to `/app`. |

## 9. Report catalogue (Xero Reports home vs goXero)

Mapping is by report name. goXero rows come from `web/src/lib/reports-catalog.ts` (a row with
`href: null` is shown as unavailable) and the report routes `R:375-398`. Accuracy of the DONE
rows is in section 13.

### Business overview

| Xero report | Mark | goXero evidence / gap |
|---|---|---|
| Balance Sheet | DONE | `W/reports/balance-sheet`, `R:380` |
| Budget Manager | MISSING | catalogue `href: null`; no budget table in `migrations/` |
| Budget Summary | PARTIAL | Page and `R:391` exist and render Xero's layout, but there is no budget data to show; the report states that (`H/report.go:443-453`) |
| Budget Variance | MISSING | catalogue `href: null` |
| Cash Summary | DONE | `W/reports/cash-summary`, `R:389` |
| Contact Transactions - Summary | MISSING | catalogue `href: null` |
| Executive Summary | PARTIAL | `W/reports/executive-summary`, `R:390`; 12 KPI rows only (`P/report.go` `ExecutiveSummary`). No invoice counts, no debtor/creditor days, no yearly-average or variance columns (`H/report_render.go:923`) |
| Income and Expenses by Contact | MISSING | catalogue `href: null` |
| Income Statement (P&L) | DONE | `W/reports/profit-and-loss`, `R:378-379` |
| Management Report | MISSING | catalogue `href: null` |
| Tracking Summary | MISSING | catalogue `href: null`; reports ignore tracking splits (`H/report.go:39-42` "Not yet implemented") |

### Sales

| Xero report | Mark | goXero evidence / gap |
|---|---|---|
| AR Aging Detail | DONE | `W/reports/aged-receivables-by-contact`, `R:386` |
| AR Aging Summary | DONE | `W/reports/aged-receivables`, `R:381` |
| Billable Expenses - Outstanding | MISSING | catalogue `href: null` |
| Customer Days to Pay Detail / Summary | MISSING | not in catalogue; `grep -rli "days to pay" internal web/src` empty |
| Customer Invoice Activity | MISSING | not in catalogue; grep empty |
| Receivable Invoice Detail / Summary | MISSING | catalogue `href: null`. `/reports/invoice-summary` (`R:376`) is a KPI object, deliberately not a report (`H/report.go:476-480`) |

### Purchases

| Xero report | Mark | goXero evidence / gap |
|---|---|---|
| AP Aging Detail | DONE | `W/reports/aged-payables-by-contact`, `R:387` |
| AP Aging Summary | DONE | `W/reports/aged-payables`, `R:382` (includes an Expense Claims block) |
| Expense Claim Detail | MISSING | catalogue `href: null` |
| Payable Invoice Detail / Summary | MISSING | catalogue `href: null` |
| Supplier Bill Activity | MISSING | not in catalogue; grep empty |
| Supplier Days to Pay Detail / Summary | MISSING | not in catalogue; grep empty |

### Accounting

| Xero report | Mark | goXero evidence / gap |
|---|---|---|
| Account Summary | MISSING | catalogue `href: null` (deliberately not aliased to Bank Summary) |
| Account Transactions | DONE | `W/reports/account-transactions`, `R:395` |
| Bank Reconciliation | UI-ONLY | `W/reports/bank-reconciliation` builds from `accountApi` + `statementApi.balance` (`:27-34`); no `/reports` endpoint |
| Bank Reconciliation Detail | MISSING | catalogue `href: null` |
| Bank Summary | DONE | `W/reports/bank-summary`, `R:388` |
| Blank Report | MISSING | catalogue `href: null` |
| Business Cash Flow Summary | MISSING | catalogue row points at Cash Summary; `W/reports/cash-flow` just redirects to it. Not a separate report |
| Cash Validation Customer Report | MISSING | catalogue `href: null` |
| Depreciation / Disposal Schedule, Fixed Asset Reconciliation | MISSING | no fixed-asset register (section 4) |
| Duplicate Statement Lines | MISSING | catalogue `href: null`; duplicate detection exists only at import (`P/bank_statement.go:497`) |
| Foreign Currency Gains and Losses | MISSING | catalogue `href: null`; documents are posted unconverted (section 13) |
| General Ledger Detail | DONE | `W/reports/general-ledger-detail`, `R:396` |
| General Ledger Exceptions | MISSING | catalogue `href: null` |
| General Ledger Summary | PARTIAL | `W/reports/general-ledger` calls `/reports/general-ledger`, which `R:397` routes to the same `GeneralLedgerDetail` handler: a detail report under a summary label |
| Journal Report | DONE | `W/reports/journal-report`, `R:394` |
| Owner's Equity Summary | MISSING | catalogue `href: null`; `grep -rniE "owner'?s equity" internal` empty |
| Reconciliation Reports | MISSING | catalogue `href: null` |
| Trial Balance | DONE | `W/reports/trial-balance`, `R:377` |
| Trial Balance by Date Range | PARTIAL | catalogue points at the same page; it takes `date` + `fromDate`, no separate range report |
| Uncoded Statement Lines | PARTIAL | `W/reports/uncoded-statement-lines` lists `statementApi.list({status:'NEW'})` (`:59`), no `/reports` endpoint, no client sharing/commenting |

### Tax

| Xero report | Mark | goXero evidence / gap |
|---|---|---|
| 1099 Report | MISSING | no 1099 code anywhere |
| Custom Sales Tax Report | PARTIAL | catalogue aliases it to the Sales Tax page; no custom rules |
| Sales Tax Report | DONE | `W/reports/sales-tax`, `R:392-393` |
| Tax Reconciliation | MISSING | catalogue `href: null` |

### Inventory and Projects

| Xero report | Mark | goXero evidence / gap |
|---|---|---|
| Backorder History, Open Backorders | MISSING | no backorder concept: `grep -rli backorder internal` empty (two migration hits are a credit-note line description) |
| Inventory Item Details / List / Summary | MISSING | catalogue `href: null`; items carry `IsTrackedAsInventory`, `QuantityOnHand` (`internal/models/item.go`) but nothing reports on them |
| Sales By Item | MISSING | catalogue `href: null` |
| Detailed Time, Project Details, Project Financials, Project Summary | MISSING | no projects module (section 7) |

Totals over Xero's 63 named reports (a row naming Detail/Summary counts as two): DONE 13,
PARTIAL 6, UI-ONLY 1, MISSING 43.

## 10. Resources with an API but no UI (not in Xero's menu one-to-one)

All checked with `grep -rlF "<path>" web/src` returning nothing.

| Resource | Router | Note |
|---|---|---|
| Credit notes (+ allocations) | `R:190-196` | no UI; posts to GL (`P/gl.go` `postCreditNoteJournal`) |
| Prepayments, Overpayments | `R:268-276` | no UI (the payments page only mentions prepayments in text) |
| Repeating invoices | `R:278-281` | no scheduler either |
| Batch payments | `R:264-266` | |
| Linked transactions | `R:283-286` | |
| Bank transfers | `R:206-208` | UI transfers go through `statementApi.transfer` |
| Journals (GL list) | `R:225` | read-only API |
| Currencies | `R:244-245` | `currencyApi` has no caller |
| Contact groups, Tracking categories, Branding themes, Tax rates | `R:164-171`, `R:250-257`, `R:247-248`, `R:150-155` | see sections 2, 4, 5, 6 |
| Spend/Receive money (create) | `R:198-204` | quick-add links go to the read-only `W/bank-transactions/+page.svelte`; creation is only via statement-line coding |

## 11. Settings hub

`W/settings/+page.svelte` has 10 rows flagged `wip` (subscription, online payments, check styles,
online bill payments, peer invoicing, tracking categories, auto sales tax, registered states,
custom contact links, staff permissions). Working pages: organisation, email (both `orgApi.update`),
users (list only, "Invite" disabled: `W/settings/users/+page.svelte:101`), connected apps
(static, no API call), conversion balances. Financial settings: see section 4.

## 12. Eight biggest gaps

1. Projects (projects, time entries, staff time, 4 reports): nothing exists.
2. Fixed assets and the three depreciation/disposal/reconciliation reports: nothing exists.
3. UI for existing API resources: credit notes, prepayments, overpayments, repeating invoices,
   batch payments, purchase orders, expenses/receipts/claims, contact groups, tax rates,
   tracking categories, history and notes.
4. Editing: no edit for invoices/bills, contacts, items, quotes (no create either), manual
   journals (no create); Spend/Receive money cannot be created directly.
5. 43 of Xero's 63 catalogue reports are MISSING (budgets, tracking, inventory, receivable/payable
   invoice reports, days-to-pay, activity, GL exceptions, reconciliation packs).
6. Money in and out of the app: no online payments or gateway, invoice email sends nothing,
   no cheques, no payment portal.
7. Tax: no 1099, no Tax Reconciliation, no tax-rate editor, Sales Tax unverified for 0% data.
8. Report engine: no multi-period, tracking or budget support; foreign-currency documents
   unconverted; Home figures capped at 200 invoices / 500 bank transactions.

## 13. Report calculation status

Two Xero datasets have been used. Do not confuse them.

* **Demo Company (Global) `!!6Sp3`**, captured 2026-09-11: `docs/xero-reference/`, imported by
  migrations `00023`/`00024`; results in `docs/reports-verification.md` and
  `docs/reports-xero-parity-summary.md`. Tests on `main`: `H/reports_parity_integration_test.go`,
  `H/reports_aged_xero_integration_test.go`, `H/reports_values_integration_test.go`.
* **Demo Company (US)**, captured 2026-12-15: `internal/handlers/testdata/xero_us/` (README.md,
  `expected.json`, `journal.csv`, `chart.csv`, `aged_*.csv`) and
  `reports_xero_us_{parity,aged,exec_summary}_integration_test.go`, `xero_us_fixture_test.go`.
  **These exist only on the unmerged branch `fix/reports-xero-us-parity` (head `a6c72f1`), not on
  `main` (`5195da4`).** The branch also changes `P/report.go`, `P/gl.go`, `P/invoice.go`; the code
  claims below were read on both trees and agree unless stated.

| goXero report | Verified against Xero figures? | Where |
|---|---|---|
| Trial Balance | Yes (US, 3 dates; Global) | `TestXeroUS_TrialBalance`; `docs/reports-verification.md` section 1.2, `docs/trial-balance-net-basis.md` |
| Profit and Loss | Yes (US, 1 Jan-15 Dec and 1 Jul-30 Sep 2026; Global) | `TestXeroUS_ProfitAndLoss`; reports-verification 1.3 |
| Balance Sheet | Yes (US, 31 Dec/30 Nov/31 Oct 2026; Global) | `TestXeroUS_BalanceSheet`; reports-verification 1.4 |
| Bank Summary | Yes (US, Dec 2026 and FY2026; Global) | `TestXeroUS_BankSummary`; reports-verification 1.5 |
| Aged Receivables / Payables (summary) | Yes (US as at 31 Dec 2026, `periodSize=30`, per contact plus AR/AP control accounts 120/200; Global to the cent) | `TestXeroUS_Aged`; `docs/xero-aged-parity.md` |
| Aged by contact | Layout only: summary and by-contact Total rows are equal, bad `periodSize` gives 400. Row values are not compared with Xero's Aging Detail | `TestXeroUS_AgedPeriodSize` |
| Executive Summary | Partly: 12 lines for Dec 2026 (cash, P&L, net assets, Debtors, Creditors) | `reports_xero_us_exec_summary_integration_test.go` |
| Cash Summary | Global only (`docs/cash-summary-xero-rule.md` reproduces the capture line by line; residuals labelled contamination or rounding). **Not US** | below |
| Account Transactions, GL Detail, Journal Report | Global only; `reports-verification.md` verdict: differences beyond the 250.00 contamination. No US assertion although `journal.csv` is the US journal | `docs/reports-verification.md` Verdict table |
| Sales Tax / BAS | No Xero capture in either dataset (verdict "no Xero capture to compare") | below |
| Budget Summary, Form 1120, Bank Reconciliation, Uncoded Lines | No Xero figures (Budget Summary has no budget data) | `docs/reports-verification.md` 1.12-1.13 |

### Not verified, each claim checked in code

| Claim | Evidence |
|---|---|
| Cash Summary per-account attribution is unverified for the US ledger | The US fixture inserts only journal lines, with `net_amount`/`gross_amount` and no document links (`xero_us_fixture_test.go:126-129`, branch only); `CashSummary` attributes cash by looking through AR/AP to `payments`/`invoices` (`P/report.go:854-857`). `testdata/xero_us/README.md`: "Reports that need invoices and payments (Cash Summary, Sales Tax) ... are not yet asserted". `expected.json` has keys `tb, balance_sheet, pnl, bank_summary, aging` only, and no `xero_us` test requests `/reports/cash-summary`. |
| Sales Tax / BAS unverified for 0%-tax data | `SalesTaxByRate` treats a line as "determined" if `tax_amount <> 0` or its rate is 0% (`P/report.go:1135-1215`), i.e. a 0% row prints 0.00 as an answer. The US chart's tax codes are "Tax Exempt (0%)" (`chart.csv`) and the US journal fixture carries no `tax_type`/`tax_amount`, so no US figure reaches this query. Existing tests are goXero-only (`H/reports_backend_fixes_integration_test.go:465`, `reports_tax_sign_integration_test.go` (branch only), `docs/sales-tax-tax-amount.md`). |
| Foreign-currency documents are posted unconverted | `currency_code`/`currency_rate` are stored on invoices, credit notes, bank transactions, transfers, quotes and POs, but `grep -rniE "currency_?rate" P/gl.go P/report.go H/report*.go` returns nothing; `postInvoiceJournal` posts `inv.Total` and line amounts as given (`P/gl.go:227-300`). No Foreign Currency Gains and Losses report. |
| Prepayments and overpayments are not in the Aged reports | `Aged`/`AgedByContact` read only `invoices` (`outstandingInvoices`, `P/report.go:540-548`). On the branch `outstandingDocuments` adds credit notes and states "Prepayments and overpayments are not included: nothing records when their credit was used" (`P/report.go:655-665`). Xero's catalogue text says its aged detail includes overpayments (`reports-catalog.ts`). |
| Executive Summary invoice count and day averages are not covered | The report returns 12 KPIs, none a count or a days figure (`P/report.go:1377-1431`). The US test header says "The invoice count and the day averages need the full document history and are not covered". |
| Report query parameters | `H/report.go:39-42` states `periods`/`timeframe`, `trackingCategoryID` splits, `standardLayout`, `paymentsOnly` are ignored; `AGENTS.md` and `internal/handlers/AGENTS.md` still say the reports accept them. |
