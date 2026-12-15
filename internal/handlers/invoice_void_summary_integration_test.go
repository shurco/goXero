package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// invoicefixGLBalance is the ledger's signed balance (debit positive) of
// account `code` over every posting dated on or before `asOf`.
func invoicefixGLBalance(t *testing.T, h *appHarness, code, asOf string) decimalLike {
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

// Voiding an invoice that carries a payment must be refused, or it strands the
// payment journal and drives AR negative.
func TestInvoiceFix_VoidInvoiceWithPaymentIsRefused(t *testing.T) {
	h := newHarness(t)
	resetLedger(t, h)
	contact := createContact(t, h, "InvoiceFix "+t.Name())
	inv := postInvoice(t, h, "ACCREC", contact, "2026-01-05T00:00:00Z", "2026-02-05T00:00:00Z", "100")
	postPaymentForInvoice(t, h, "ACCREC", inv, "090", "40", "2026-01-20")
	assertMoney(t, "AR before the void", invoicefixGLBalance(t, h, "610", "2026-12-31"), "60.00")

	status, body := h.do(t, http.MethodDelete, "/api/v1/invoices/"+inv, nil, true)

	assert.GreaterOrEqual(t, status, 400, "Xero refuses to void an invoice that has payments: %s", string(body))
	assertMoney(t, "AR after the void attempt", invoicefixGLBalance(t, h, "610", "2026-12-31"), "60.00")
}

// Invoice Summary's totalDue counts only open (AUTHORISED) receivables.
func TestInvoiceFix_InvoiceSummaryTotalDue(t *testing.T) {
	h := newHarness(t)
	resetLedger(t, h)
	contact := createContact(t, h, "InvoiceFix "+t.Name())
	postInvoice(t, h, "ACCREC", contact, "2026-01-05T00:00:00Z", "2026-02-05T00:00:00Z", "100")
	voided := postInvoice(t, h, "ACCREC", contact, "2026-01-06T00:00:00Z", "2026-02-06T00:00:00Z", "50")
	status, body := h.do(t, http.MethodDelete, "/api/v1/invoices/"+voided, nil, true)
	require.Equal(t, http.StatusNoContent, status, string(body))

	totalDue := func() decimalLike {
		status, body := h.do(t, http.MethodGet, "/api/v1/reports/invoice-summary", nil, true)
		require.Equal(t, http.StatusOK, status, string(body))
		var s struct {
			TotalDue json.Number `json:"totalDue"`
		}
		require.NoError(t, json.Unmarshal(body, &s))
		return dec(s.TotalDue.String())
	}
	assertMoney(t, "a voided invoice owes nothing", totalDue(), "100.00")

	postInvoice(t, h, "ACCPAY", createContact(t, h, "InvoiceFix supplier "+t.Name()),
		"2026-01-07T00:00:00Z", "2026-02-07T00:00:00Z", "70")
	assertMoney(t, "a bill is not a receivable", totalDue(), "100.00")
}
