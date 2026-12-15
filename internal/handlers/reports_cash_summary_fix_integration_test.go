package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// cashsumPostCreditNote authorises an ACCRECCREDIT of `amount` on account 200
// and returns its id.
func cashsumPostCreditNote(t *testing.T, h *appHarness, contactID, date, amount string) string {
	t.Helper()
	status, body := h.do(t, http.MethodPost, "/api/v1/credit-notes", map[string]any{
		"Type": "ACCRECCREDIT", "Status": "AUTHORISED", "ContactID": contactID,
		"Date": date, "LineAmountTypes": "Exclusive",
		"LineItems": []map[string]any{{
			"Description": "cash summary", "Quantity": "1", "UnitAmount": amount,
			"AccountCode": "200", "TaxAmount": "0",
		}},
	}, true)
	require.Equal(t, http.StatusCreated, status, string(body))
	var env struct {
		CreditNotes []struct {
			CreditNoteID string `json:"CreditNoteID"`
		} `json:"CreditNotes"`
	}
	require.NoError(t, json.Unmarshal(body, &env))
	require.NotEmpty(t, env.CreditNotes)
	return env.CreditNotes[0].CreditNoteID
}

// cashsumPaymentIDs lists the invoice's payments, oldest first.
func cashsumPaymentIDs(t *testing.T, h *appHarness, invoiceID string) []string {
	t.Helper()
	rows, err := h.repos.Pool.Query(context.Background(),
		`SELECT payment_id::text FROM payments WHERE invoice_id = $1 ORDER BY date, created_at`, invoiceID)
	require.NoError(t, err)
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		require.NoError(t, rows.Scan(&id))
		ids = append(ids, id)
	}
	require.NoError(t, rows.Err())
	return ids
}

// Cash Summary must ignore voided payments and must count an allocated credit
// note once however many payments settle the invoice.
func TestCashSummary_VoidedPaymentAndCreditNoteShare(t *testing.T) {
	t.Run("a voided payment is not income", func(t *testing.T) {
		h := newHarness(t)
		resetLedger(t, h)
		contact := createContact(t, h, "CashSum voided "+t.Name())
		inv := postInvoiceWithLines(t, h, "ACCREC", contact,
			"2026-02-03T00:00:00Z", "2026-03-03T00:00:00Z", invoiceLineOn("200", "100"))
		postPaymentForInvoice(t, h, "ACCREC", inv, "090", "60", "2026-02-10")
		postPaymentForInvoice(t, h, "ACCREC", inv, "090", "40", "2026-02-11")
		ids := cashsumPaymentIDs(t, h, inv)
		require.Len(t, ids, 2)
		status, body := h.do(t, http.MethodDelete, "/api/v1/payments/"+ids[1], nil, true)
		require.Equal(t, http.StatusNoContent, status, string(body))

		cash := cashSummaryReport(t, h)
		assertMoney(t, "net cash movement", valueByLabel(t, cash, "Net Cash Movement"), "60.00")
		assertMoney(t, "income is the 60 actually received", valueByLabel(t, cash, "Total Income"), "60.00")
	})
	t.Run("an allocated credit note is counted once", func(t *testing.T) {
		h := newHarness(t)
		resetLedger(t, h)
		contact := createContact(t, h, "CashSum credit "+t.Name())
		inv := postInvoiceWithLines(t, h, "ACCREC", contact,
			"2026-02-03T00:00:00Z", "2026-03-03T00:00:00Z", invoiceLineOn("200", "60"), invoiceLineOn("260", "40"))
		cn := cashsumPostCreditNote(t, h, contact, "2026-02-04T00:00:00Z", "30") // credits account 200
		status, body := h.do(t, http.MethodPost, "/api/v1/credit-notes/"+cn+"/allocations",
			map[string]any{"invoiceId": inv, "amount": "30", "date": "2026-02-05"}, true)
		require.Equal(t, http.StatusCreated, status, string(body))
		postPaymentForInvoice(t, h, "ACCREC", inv, "090", "35", "2026-02-10")
		postPaymentForInvoice(t, h, "ACCREC", inv, "090", "35", "2026-02-11")

		cash := cashSummaryReport(t, h)
		assertMoney(t, "net cash movement", valueByLabel(t, cash, "Net Cash Movement"), "70.00")
		// Sales 60 less the 30 credit note, other revenue 40.
		assertMoney(t, "Sales (200) = 60 - 30", accountRowValue(t, cash, "200", 1), "30.00")
		assertMoney(t, "Other Revenue (260)", accountRowValue(t, cash, "260", 1), "40.00")
	})
}
