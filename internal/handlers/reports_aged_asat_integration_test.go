package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// agedGLBalance is the ledger's own signed balance (debit positive) of account
// `code`, over every posting dated on or before `asOf`.
func agedGLBalance(t *testing.T, h *appHarness, code, asOf string) decimalLike {
	t.Helper()
	var f decimalLike
	require.NoError(t, h.repos.Pool.QueryRow(context.Background(), `
		SELECT COALESCE(SUM(l.net_amount),0)
		  FROM gl_journal_lines l
		  JOIN gl_journals j ON j.journal_id = l.journal_id
		  JOIN accounts a ON a.account_id = l.account_id
		 WHERE j.organisation_id = $1 AND a.code = $2 AND j.journal_date <= $3::date`,
		seedDemoOrgID, code, asOf).Scan(&f.f))
	return f
}

// agedReportTotal reads an aged report's Total row; an empty report is 0.
func agedReportTotal(t *testing.T, h *appHarness, path string) decimalLike {
	t.Helper()
	rows := allRows(fetchReport(t, h, path))
	for i := len(rows) - 1; i >= 0; i-- {
		if r := rows[i]; r.RowType == "SummaryRow" && len(r.Cells) > 0 && r.Cells[0].Value == "Total" {
			return dec(cell(r, len(r.Cells)-1))
		}
	}
	return dec("0")
}

// agedPostCreditNote authorises an ACCRECCREDIT of `amount` on account 200.
func agedPostCreditNote(t *testing.T, h *appHarness, contactID, date, amount string) {
	t.Helper()
	status, body := h.do(t, http.MethodPost, "/api/v1/credit-notes", map[string]any{
		"Type": "ACCRECCREDIT", "Status": "AUTHORISED", "ContactID": contactID,
		"Date": date, "LineAmountTypes": "Exclusive", "LineItems": []map[string]any{{
			"Description": "aged", "Quantity": "1", "UnitAmount": amount,
			"AccountCode": "200", "TaxAmount": "0",
		}},
	}, true)
	require.Equal(t, http.StatusCreated, status, string(body))
	var env struct {
		CreditNotes []struct{ CreditNoteID string } `json:"CreditNotes"`
	}
	require.NoError(t, json.Unmarshal(body, &env))
	require.NotEmpty(t, env.CreditNotes)
}

// Aged reports and the Executive Summary are as-at the report date: a payment
// made after that date must not change the earlier report.
func TestAgedIsAsAtThePaymentDate(t *testing.T) {
	h := newHarness(t)
	resetLedger(t, h)
	contact := createContact(t, h, "AgedAsAt "+t.Name())
	inv := postInvoice(t, h, "ACCREC", contact, "2026-01-05T00:00:00Z", "2026-02-05T00:00:00Z", "100")
	postPaymentForInvoice(t, h, "ACCREC", inv, "090", "100", "2026-03-10")

	before := agedReportTotal(t, h, "/api/v1/reports/aged-receivables?date=2026-02-28")
	assertMoney(t, "aged receivables 2026-02-28 (before the payment)", before, "100.00")
	exec := fetchReport(t, h, "/api/v1/reports/executive-summary?date=2026-02-28")
	assertMoney(t, "executive summary AR 2026-02-28", valueByLabel(t, exec, "Accounts receivable"), "100.00")

	after := agedReportTotal(t, h, "/api/v1/reports/aged-receivables?date=2026-03-31")
	assertMoney(t, "aged receivables 2026-03-31 (after the payment)", after, "0.00")
}

// Aged receivables include unallocated credit notes as negatives, so the total
// equals the Accounts Receivable control balance.
func TestAgedIncludesUnallocatedCreditNotes(t *testing.T) {
	h := newHarness(t)
	resetLedger(t, h)
	contact := createContact(t, h, "AgedCN "+t.Name())
	postInvoice(t, h, "ACCREC", contact, "2026-01-05T00:00:00Z", "2026-02-05T00:00:00Z", "100")
	agedPostCreditNote(t, h, contact, "2026-01-10T00:00:00Z", "30")

	ar := agedGLBalance(t, h, "610", "2026-03-31")
	assertMoney(t, "AR control account in the ledger", ar, "70.00")
	bs := fetchReport(t, h, "/api/v1/reports/balance-sheet?date=2026-03-31")
	assertMoney(t, "balance sheet Accounts Receivable", accountRowValue(t, bs, "610", 1), "70.00")

	aged := agedReportTotal(t, h, "/api/v1/reports/aged-receivables?date=2026-03-31")
	assertMoney(t, "aged receivables total (invoice 100 less credit note 30)", aged, "70.00")
	assertEqMoney(t, "aged total == AR control balance", aged, ar)
}
