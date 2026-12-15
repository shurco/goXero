package handlers_test

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/shurco/goxero/internal/models"
)

// The Xero "Demo Company (US)" ledger, captured from the live organisation on
// 2026-12-15 (see testdata/xero_us/README.md for provenance). It is loaded into
// an organisation of its own — chart of accounts and every journal line — so the
// report endpoints can be asserted against the figures Xero itself printed for
// the very same ledger, not against numbers this repo derived.

// xeroUSAccountClass maps a Xero Chart of Accounts "Type" (the CSV column) to
// the account type, class and system role the Xero API reports for it.
var xeroUSAccountClass = map[string]struct{ typ, class, system string }{
	"Bank":                      {models.AccountTypeBank, "ASSET", ""},
	"Accounts Receivable":       {models.AccountTypeCurrent, "ASSET", "DEBTORS"},
	"Current Asset":             {models.AccountTypeCurrent, "ASSET", ""},
	"Inventory":                 {models.AccountTypeInventory, "ASSET", ""},
	"Fixed Asset":               {models.AccountTypeFixed, "ASSET", ""},
	"Tracking":                  {models.AccountTypeCurrent, "ASSET", "TRACKINGTRANSFERS"},
	"Accounts Payable":          {models.AccountTypeCurrLiab, "LIABILITY", "CREDITORS"},
	"Current Liability":         {models.AccountTypeCurrLiab, "LIABILITY", ""},
	"Unpaid Expense Claims":     {models.AccountTypeCurrLiab, "LIABILITY", "UNPAIDEXPCLM"},
	"Wages Payable":             {models.AccountTypeCurrLiab, "LIABILITY", ""},
	"Sales Tax":                 {models.AccountTypeCurrLiab, "LIABILITY", "GST"},
	"Historical Adjustment":     {models.AccountTypeCurrLiab, "LIABILITY", "HISTORICAL"},
	"Rounding":                  {models.AccountTypeCurrLiab, "LIABILITY", "ROUNDING"},
	"Non-current Liability":     {models.AccountTypeTermLiab, "LIABILITY", ""},
	"Equity":                    {models.AccountTypeEquity, "EQUITY", ""},
	"Retained Earnings":         {models.AccountTypeEquity, "EQUITY", "RETAINEDEARNINGS"},
	"Revenue":                   {models.AccountTypeRevenue, "REVENUE", ""},
	"Direct Costs":              {models.AccountTypeDirectCosts, "EXPENSE", ""},
	"Expense":                   {models.AccountTypeExpense, "EXPENSE", ""},
	"Bank Revaluations":         {models.AccountTypeExpense, "EXPENSE", "BANKCURRENCYGAIN"},
	"Unrealized Currency Gains": {models.AccountTypeExpense, "EXPENSE", "UNREALISEDCURRENCYGAIN"},
	"Realized Currency Gains":   {models.AccountTypeExpense, "EXPENSE", "REALISEDCURRENCYGAIN"},
}

// xeroUSOrg is the organisation holding the captured ledger.
type xeroUSOrg struct {
	h     *appHarness
	orgID uuid.UUID
}

func readCSV(t *testing.T, name string) [][]string {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "xero_us", name))
	require.NoError(t, err)
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	require.NoError(t, err)
	return rows[1:] // header
}

// newXeroUSOrg creates the organisation, links the harness user to it, and loads
// the captured chart of accounts and journals.
func newXeroUSOrg(t *testing.T) xeroUSOrg {
	t.Helper()
	h := newHarness(t)
	ctx := context.Background()

	org := &models.Organisation{
		Name: "Demo Company (US)", BaseCurrency: "USD", CountryCode: "US",
		FinancialYearEndDay: 31, FinancialYearEndMonth: 12,
	}
	require.NoError(t, h.repos.Organisations.Create(ctx, org))
	_, err := h.repos.Pool.Exec(ctx,
		`INSERT INTO organisation_users (organisation_id, user_id, role) VALUES ($1,$2,'ADMIN')`,
		org.OrganisationID, seedDemoUserID)
	require.NoError(t, err)

	accountIDs := map[string]uuid.UUID{}
	for _, r := range readCSV(t, "chart.csv") {
		code, name, typ := r[0], r[1], r[2]
		m, ok := xeroUSAccountClass[typ]
		require.Truef(t, ok, "chart type %q has no mapping", typ)
		var id uuid.UUID
		require.NoError(t, h.repos.Pool.QueryRow(ctx,
			`INSERT INTO accounts (organisation_id, code, name, type, class, status, system_account)
			 VALUES ($1,$2,$3,$4,$5,'ACTIVE',NULLIF($6,'')) RETURNING account_id`,
			org.OrganisationID, code, name, m.typ, m.class, m.system).Scan(&id))
		accountIDs[code] = id
	}

	// journal.csv: date, journal_id, code, debit, credit, reverses — lines of one
	// Xero journal are adjacent, so a change of journal_id starts the next one.
	// A voided payment leaves a journal and the one that reverses it. goXero
	// deletes the posting on void instead (postPaymentReversal), so neither half
	// of such a pair is loaded: both cancel in every balance, and only the gross
	// Cash Received / Cash Spent columns would tell them apart from live cash.
	journals := readCSV(t, "journal.csv")
	voided := map[string]bool{}
	for _, r := range journals {
		if r[5] != "" {
			voided[r[1]], voided[r[5]] = true, true
		}
	}
	var journalID uuid.UUID
	var lastXeroID string
	for _, r := range journals {
		date, xeroID, code, debit, credit := r[0], r[1], r[2], r[3], r[4]
		if voided[xeroID] {
			continue
		}
		if xeroID != lastXeroID {
			lastXeroID = xeroID
			require.NoError(t, h.repos.Pool.QueryRow(ctx,
				`INSERT INTO gl_journals (organisation_id, reference, source_type, journal_date)
				 VALUES ($1,$2,'MANUALJOURNAL',$3) RETURNING journal_id`,
				org.OrganisationID, "xero-"+xeroID, date).Scan(&journalID))
		}
		_, err := h.repos.Pool.Exec(ctx,
			`INSERT INTO gl_journal_lines (journal_id, account_id, net_amount, gross_amount)
			 VALUES ($1,$2,$3::numeric - $4::numeric,$3::numeric - $4::numeric)`,
			journalID, accountIDs[code], debit, credit)
		require.NoError(t, err)
	}
	return xeroUSOrg{h: h, orgID: org.OrganisationID}
}

// report fetches a report for the Xero US organisation.
func (x xeroUSOrg) report(t *testing.T, path string) xeroReportEnvelope {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+x.h.token)
	req.Header.Set("Xero-Tenant-Id", x.orgID.String())
	resp, err := x.h.app.Test(req, fiber.TestConfig{Timeout: 0})
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode, path)
	var env xeroReportEnvelope
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&env), path)
	return env
}
