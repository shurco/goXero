package handlers_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

// Profit & Loss without fromDate starts at the organisation's financial year
// start, not at 1 January.
func TestHTTP_ProfitAndLoss_DefaultFromIsFinancialYearStart(t *testing.T) {
	h := newHarness(t)
	resetLedger(t, h)
	_, err := h.repos.Pool.Exec(context.Background(),
		`UPDATE organisations SET financial_year_end_month = 6, financial_year_end_day = 30
		  WHERE organisation_id = $1`, seedDemoOrgID)
	require.NoError(t, err)
	postManualJournal(t, h, "2026-03-15T00:00:00Z", "prior financial year",
		journalLine("090", "100"), journalLine("200", "-100"))
	postManualJournal(t, h, "2026-08-15T00:00:00Z", "current financial year",
		journalLine("090", "50"), journalLine("200", "-50"))

	// The year ends 30 June, so the one containing 30 Sep 2026 starts 1 Jul 2026.
	env := fetchReport(t, h, "/api/v1/reports/profit-and-loss?toDate=2026-09-30")
	assertMoney(t, "income since 1 July 2026 only", valueByLabel(t, env, "Total income"), "50.00")
}
