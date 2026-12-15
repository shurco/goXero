package handlers_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The Executive Summary lines that follow from the general ledger alone, as Xero
// printed them for December 2026 (testdata/xero_us/README.md). Debtors and
// Creditors come from invoices, so they are asserted with the aged reports; the
// invoice count and the day averages need documents and are not covered.
func TestXeroUS_ExecutiveSummary(t *testing.T) {
	x := newXeroUSOrg(t)
	env := x.report(t, "/api/v1/reports/executive-summary?fromDate=2026-12-01&toDate=2026-12-31")
	got := map[string]string{}
	for _, r := range accountRows(env) {
		got[r.Name] = r.col(1).StringFixed(2)
	}
	// goXero label -> Xero's figure
	want := map[string]string{
		"Cash received":          "6337.25",
		"Cash spent":             "9433.46",
		"Cash surplus/(deficit)": "-3096.21",
		"Closing bank balance":   "-65.08",
		"Income":                 "13360.35",
		"Direct costs":           "840.00",
		"Gross Profit":           "12520.35",
		"Other Expenses":         "11033.13",
		"Net Profit":             "1487.22",
		"Net assets":             "-5171.61",
	}
	for label, figure := range want {
		assert.Equalf(t, figure, got[label], "%s", label)
	}
}
