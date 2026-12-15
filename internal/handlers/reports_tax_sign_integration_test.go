package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// taxsignGLBalance is the ledger's own signed balance (debit positive) of
// account `code`, over every posting dated on or before `asOf`.
func taxsignGLBalance(t *testing.T, h *appHarness, code, asOf string) decimalLike {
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

// taxsignPostCreditNote posts an authorised credit note of one line coded to
// `accountCode`; the tax is coded to `taxType` unless it is zero.
func taxsignPostCreditNote(t *testing.T, h *appHarness, cnType, contactID, date, accountCode, taxType, amount, tax string) {
	t.Helper()
	line := map[string]any{
		"Description": "tax sign", "Quantity": "1", "UnitAmount": amount,
		"AccountCode": accountCode, "TaxAmount": tax,
	}
	if tax != "0" {
		line["TaxType"] = taxType
	}
	status, body := h.do(t, http.MethodPost, "/api/v1/credit-notes", map[string]any{
		"Type": cnType, "Status": "AUTHORISED", "ContactID": contactID,
		"Date": date, "LineAmountTypes": "Exclusive", "LineItems": []map[string]any{line},
	}, true)
	require.Equal(t, http.StatusCreated, status, string(body))
	var env struct {
		CreditNotes []struct {
			CreditNoteID string `json:"CreditNoteID"`
		} `json:"CreditNotes"`
	}
	require.NoError(t, json.Unmarshal(body, &env))
	require.NotEmpty(t, env.CreditNotes)
}

// A credit note must reduce Tax Collected, not add to it.
func TestTaxSign_CreditNoteTaxReducesTaxCollected(t *testing.T) {
	h := newHarness(t)
	resetLedger(t, h)
	contact := createContact(t, h, "TaxSign "+t.Name())
	postInvoiceWithLines(t, h, "ACCREC", contact, "2026-04-02T00:00:00Z", "2026-04-30T00:00:00Z",
		map[string]any{"Description": "taxed", "Quantity": "1", "UnitAmount": "100",
			"AccountCode": "200", "TaxType": "OUTPUT", "TaxAmount": "10"})
	taxsignPostCreditNote(t, h, "ACCRECCREDIT", contact, "2026-04-05T00:00:00Z", "200", "OUTPUT", "50", "5")

	for _, path := range []string{"sales-tax", "bas"} {
		env := fetchReport(t, h, "/api/v1/reports/"+path+"?fromDate=2026-04-01&toDate=2026-04-30")
		rows := amountRows(env)
		require.Len(t, rows, 1, path)
		assertMoney(t, path+" net sales (100 - 50)", dec(cell(rows[0], 1)), "50.00")
		assertMoney(t, path+" tax collected (10 - 5)", dec(cell(rows[0], 3)), "5.00")
		assertMoney(t, path+" net tax", dec(cell(rows[0], 5)), "5.00")
	}
	// The ledger agrees: 820 Sales Tax carries 10 - 5 = 5 of credit.
	assertMoney(t, "820 Sales Tax balance", taxsignGLBalance(t, h, "820", "2026-04-30"), "-5.00")
}

// A credit note on a bill must reduce Tax Paid, not add to it.
func TestTaxSign_SupplierCreditNoteTaxReducesTaxPaid(t *testing.T) {
	h := newHarness(t)
	resetLedger(t, h)
	contact := createContact(t, h, "TaxSign supplier "+t.Name())
	postInvoiceWithLines(t, h, "ACCPAY", contact, "2026-04-02T00:00:00Z", "2026-04-30T00:00:00Z",
		map[string]any{"Description": "taxed", "Quantity": "1", "UnitAmount": "100",
			"AccountCode": "310", "TaxType": "INPUT", "TaxAmount": "10"})
	taxsignPostCreditNote(t, h, "ACCPAYCREDIT", contact, "2026-04-05T00:00:00Z", "310", "INPUT", "50", "5")

	for _, path := range []string{"sales-tax", "bas"} {
		env := fetchReport(t, h, "/api/v1/reports/"+path+"?fromDate=2026-04-01&toDate=2026-04-30")
		rows := amountRows(env)
		require.Len(t, rows, 1, path)
		assertMoney(t, path+" net purchases (100 - 50)", dec(cell(rows[0], 2)), "50.00")
		assertMoney(t, path+" tax paid (10 - 5)", dec(cell(rows[0], 4)), "5.00")
		assertMoney(t, path+" net tax", dec(cell(rows[0], 5)), "-5.00")
	}
	assertMoney(t, "820 Sales Tax balance", taxsignGLBalance(t, h, "820", "2026-04-30"), "5.00")
}
