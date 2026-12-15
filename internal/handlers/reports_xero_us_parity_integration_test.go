package handlers_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Parity of the report endpoints with the figures Xero printed for the same
// ledger (Demo Company (US), see testdata/xero_us/README.md). Only the numbers
// and the rows that carry them are compared: section titles and layout differ by
// Xero region and are covered by reports_parity_integration_test.go.

type xeroUSExpected struct {
	TB           map[string][]struct{ Code, Debit, Credit string }
	BalanceSheet struct {
		Dates []string
		Rows  []struct {
			Section, Account string
			Values           []string
		}
	} `json:"balance_sheet"`
	PnL         map[string][]struct{ Section, Account, Value string }
	BankSummary map[string][]struct{ Account, Opening, Received, Spent, Closing string } `json:"bank_summary"`
}

func loadXeroUSExpected(t *testing.T) xeroUSExpected {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "xero_us", "expected.json"))
	require.NoError(t, err)
	var e xeroUSExpected
	require.NoError(t, json.Unmarshal(raw, &e))
	return e
}

func d(s string) decimal.Decimal {
	if s == "" {
		return decimal.Zero
	}
	return decimal.RequireFromString(s)
}

// flatRow is one account line of a report with the section it sits under.
type flatRow struct {
	Section string
	Name    string // without the " (code)" suffix
	Code    string
	Cells   []string
}

// accountRows flattens a report to its account rows, in order.
func accountRows(env xeroReportEnvelope) []flatRow {
	var out []flatRow
	var walk func(rows []xeroReportRow, section string)
	walk = func(rows []xeroReportRow, section string) {
		for _, r := range rows {
			if r.RowType == "Section" {
				walk(r.Rows, r.Title)
				continue
			}
			if r.RowType != "Row" || len(r.Cells) == 0 {
				continue
			}
			name, code := r.Cells[0].Value, ""
			if i := strings.LastIndex(name, " ("); i >= 0 && strings.HasSuffix(name, ")") {
				name, code = name[:i], strings.TrimSuffix(name[i+2:], ")")
			}
			cells := make([]string, len(r.Cells))
			for i, c := range r.Cells {
				cells[i] = c.Value
			}
			out = append(out, flatRow{Section: section, Name: name, Code: code, Cells: cells})
		}
	}
	walk(env.Reports[0].Rows, "")
	return out
}

func (r flatRow) col(i int) decimal.Decimal {
	if i >= len(r.Cells) {
		return decimal.Zero
	}
	return d(r.Cells[i])
}

// nonZero keeps the rows with a non-zero figure in any of the given columns:
// Xero prints only accounts that carry a balance, goXero also lists empty ones.
func nonZero(rows []flatRow, cols ...int) []flatRow {
	var out []flatRow
	for _, r := range rows {
		for _, c := range cols {
			if !r.col(c).IsZero() {
				out = append(out, r)
				break
			}
		}
	}
	return out
}

func TestXeroUS_ProfitAndLoss(t *testing.T) {
	x := newXeroUSOrg(t)
	exp := loadXeroUSExpected(t)
	ranges := map[string][2]string{
		"2026-01-01_2026-12-15": {"2026-01-01", "2026-12-15"},
		"2026-07-01_2026-09-30": {"2026-07-01", "2026-09-30"},
	}
	for key, want := range exp.PnL {
		t.Run(key, func(t *testing.T) {
			got := nonZero(accountRows(x.report(t,
				"/api/v1/reports/profit-and-loss?fromDate="+ranges[key][0]+"&toDate="+ranges[key][1])), 1)
			gotBy := map[string]string{}
			for _, r := range got {
				gotBy[r.Name] = r.col(1).StringFixed(2)
			}
			wantBy := map[string]string{}
			for _, w := range want {
				wantBy[w.Account] = d(w.Value).StringFixed(2)
			}
			assert.Equal(t, wantBy, gotBy)
		})
	}
}

func TestXeroUS_BankSummary(t *testing.T) {
	x := newXeroUSOrg(t)
	exp := loadXeroUSExpected(t)
	ranges := map[string][2]string{
		"2026-12-01_2026-12-31": {"2026-12-01", "2026-12-31"},
		"2026-01-01_2026-12-31": {"2026-01-01", "2026-12-31"},
	}
	for key, want := range exp.BankSummary {
		t.Run(key, func(t *testing.T) {
			got := nonZero(accountRows(x.report(t,
				"/api/v1/reports/bank-summary?fromDate="+ranges[key][0]+"&toDate="+ranges[key][1])), 1, 2, 3, 4)
			require.Len(t, got, len(want))
			for i, w := range want {
				assert.Equal(t, w.Account, got[i].Name)
				assert.Truef(t, d(w.Opening).Equal(got[i].col(1)), "opening %s != %s", w.Opening, got[i].Cells[1])
				assert.Truef(t, d(w.Received).Equal(got[i].col(2)), "received %s != %s", w.Received, got[i].Cells[2])
				assert.Truef(t, d(w.Spent).Equal(got[i].col(3)), "spent %s != %s", w.Spent, got[i].Cells[3])
				assert.Truef(t, d(w.Closing).Equal(got[i].col(4)), "closing %s != %s", w.Closing, got[i].Cells[4])
			}
		})
	}
}

// Xero's Trial Balance carries the year-to-date movement of a profit-and-loss
// account and the closing balance of every other one, plus the Retained Earnings
// line for the profit of the years before — which is what lets its two columns
// add to the same figure.
func TestXeroUS_TrialBalance(t *testing.T) {
	x := newXeroUSOrg(t)
	exp := loadXeroUSExpected(t)
	for date, want := range exp.TB {
		t.Run(date, func(t *testing.T) {
			rows := nonZero(accountRows(x.report(t, "/api/v1/reports/trial-balance?date="+date)), 3, 4)
			gotBy := map[string][2]string{}
			var debits, credits decimal.Decimal
			for _, r := range rows {
				gotBy[r.Code] = [2]string{r.col(3).StringFixed(2), r.col(4).StringFixed(2)}
				debits, credits = debits.Add(r.col(3)), credits.Add(r.col(4))
			}
			wantBy := map[string][2]string{}
			for _, w := range want {
				wantBy[w.Code] = [2]string{d(w.Debit).StringFixed(2), d(w.Credit).StringFixed(2)}
			}
			assert.Equal(t, wantBy, gotBy)
			assert.Truef(t, debits.Equal(credits), "year-to-date debits %s != credits %s", debits, credits)
		})
	}
}

// topSection folds Xero's nested Balance Sheet headings into goXero's three.
func topSection(s string) string {
	switch {
	case strings.HasPrefix(s, "Liabilities"):
		return "Liabilities"
	case s == "Equity":
		return "Equity"
	}
	return "Assets"
}

func TestXeroUS_BalanceSheet(t *testing.T) {
	x := newXeroUSOrg(t)
	exp := loadXeroUSExpected(t)
	for i, date := range exp.BalanceSheet.Dates {
		t.Run(date, func(t *testing.T) {
			got := map[string]string{}
			for _, r := range nonZero(accountRows(x.report(t, "/api/v1/reports/balance-sheet?date="+date)), 1) {
				got[r.Section+"/"+r.Name] = r.col(1).StringFixed(2)
			}
			want := map[string]string{}
			for _, w := range exp.BalanceSheet.Rows {
				if v := d(w.Values[i]); !v.IsZero() {
					want[topSection(w.Section)+"/"+w.Account] = v.StringFixed(2)
				}
			}
			assert.Equal(t, want, got)
		})
	}
}
