package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Aged Receivables / Payables against what Xero printed for Demo Company (US) at
// 2026-12-31 ("Aging by due date", 3 periods of 30 days). The journal fixture
// already carries the AR/AP postings, so the outstanding documents are inserted
// as rows only, straight from Xero's Aging Detail exports (aged_*.csv) — the
// reports read invoices, and posting them again would double the ledger.

const xeroUSAsAt = "2026-12-31"

// xeroUSAgedCols are Xero's column captions, in the order the report prints them.
var xeroUSAgedCols = []string{"Current", "1 - 30 Days", "31 - 60 Days", "61 - 90 Days", "Older", "Total"}

type xeroUSAgedExpected struct {
	Aging map[string][]struct {
		Contact string
		Buckets map[string]string
	}
}

func loadXeroUSAged(t *testing.T) xeroUSAgedExpected {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "xero_us", "expected.json"))
	require.NoError(t, err)
	var e xeroUSAgedExpected
	require.NoError(t, json.Unmarshal(raw, &e))
	return e
}

// seedXeroUSAged inserts the contacts and the AUTHORISED documents of one
// aging detail file. A bill's "reference" is Xero's Bill Reference, not an
// invoice number: bills share it (four US Treasury bills are all "PR-0002").
func seedXeroUSAged(t *testing.T, x xeroUSOrg, file, typ string, contacts map[string]uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	for _, r := range readCSV(t, file) {
		name, number, date, due, amount := r[0], r[1], r[2], r[3], r[4]
		if _, ok := contacts[name]; !ok {
			var id uuid.UUID
			require.NoError(t, x.h.repos.Pool.QueryRow(ctx,
				`INSERT INTO contacts (organisation_id, name) VALUES ($1,$2) RETURNING contact_id`,
				x.orgID, name).Scan(&id))
			contacts[name] = id
		}
		_, err := x.h.repos.Pool.Exec(ctx, `
			INSERT INTO invoices (organisation_id, type, contact_id, invoice_number, reference, status,
			                      date, due_date, sub_total, total, amount_due)
			VALUES ($1,$2::varchar,$3, CASE WHEN $2::text='ACCREC' THEN NULLIF($4,'') END,
			        CASE WHEN $2::text='ACCPAY' THEN NULLIF($4,'') END, 'AUTHORISED', $5,$6,$7,$7,$7)`,
			x.orgID, typ, contacts[name], number, date, due, amount)
		require.NoError(t, err)
	}
}

// glBalance is the signed (debit positive) ledger balance of account `code`.
func (x xeroUSOrg) glBalance(t *testing.T, code string) decimal.Decimal {
	t.Helper()
	var s string
	require.NoError(t, x.h.repos.Pool.QueryRow(context.Background(), `
		SELECT COALESCE(SUM(l.net_amount),0)::text
		  FROM gl_journal_lines l
		  JOIN gl_journals j ON j.journal_id = l.journal_id
		  JOIN accounts a ON a.account_id = l.account_id
		 WHERE j.organisation_id = $1 AND a.code = $2 AND j.journal_date <= $3::date`,
		x.orgID, code, xeroUSAsAt).Scan(&s))
	return d(s)
}

// agedContactRows are the report's per-contact rows, keyed by contact name.
func agedContactRows(env xeroReportEnvelope) map[string][]string {
	out := map[string][]string{}
	for _, r := range accountRows(env) {
		out[r.Name] = r.Cells[1:]
	}
	return out
}

func TestXeroUS_Aged(t *testing.T) {
	x := newXeroUSOrg(t)
	contacts := map[string]uuid.UUID{}
	seedXeroUSAged(t, x, "aged_receivables.csv", "ACCREC", contacts)
	seedXeroUSAged(t, x, "aged_payables.csv", "ACCPAY", contacts)
	exp := loadXeroUSAged(t)

	cases := []struct {
		key, path, control string
		sign               int64 // the ledger balance carries AR as a debit, AP as a credit
	}{
		{"ar", "aged-receivables", "120", 1},
		{"ap", "aged-payables", "200", -1},
	}
	for _, c := range cases {
		t.Run(c.key, func(t *testing.T) {
			env := x.report(t, "/api/v1/reports/"+c.path+"?date="+xeroUSAsAt+"&periodSize=30")

			// Xero prints no Current column for receivables, where nothing is
			// current, and empty title/total rows that are not contacts.
			want := map[string][]string{}
			for _, w := range exp.Aging[c.key] {
				if w.Contact == "Aged Payables" || w.Contact == "Total Aged Payables" {
					continue
				}
				row := make([]string, len(xeroUSAgedCols))
				for i, col := range xeroUSAgedCols {
					row[i] = d(w.Buckets[col]).StringFixed(2)
				}
				want[w.Contact] = row
			}
			got := map[string][]string{}
			var total decimal.Decimal
			for name, cells := range agedContactRows(env) {
				row := make([]string, len(cells))
				for i, v := range cells {
					row[i] = d(v).StringFixed(2)
				}
				got[name] = row
				total = total.Add(d(cells[len(cells)-1]))
			}
			assert.Equal(t, want, got, "per-contact buckets")

			// Every dollar Xero ages is a dollar of the control account.
			assert.Truef(t, total.Equal(x.glBalance(t, c.control).Mul(decimal.NewFromInt(c.sign))),
				"aged total %s != ledger account %s", total, c.control)
		})
	}
}

// The by-contact drill-down takes the same layout as the summary, and a bad
// periodSize is refused rather than silently ignored.
func TestXeroUS_AgedPeriodSize(t *testing.T) {
	x := newXeroUSOrg(t)
	contacts := map[string]uuid.UUID{}
	seedXeroUSAged(t, x, "aged_payables.csv", "ACCPAY", contacts)

	totalRow := func(env xeroReportEnvelope) []string {
		var cells []string
		for _, r := range allRows(env) {
			if r.RowType == "SummaryRow" && cell(r, 0) == "Total" {
				cells = nil
				for i := 1; i < len(r.Cells); i++ {
					cells = append(cells, d(cell(r, i)).StringFixed(2))
				}
			}
		}
		return cells
	}
	q := "?date=" + xeroUSAsAt + "&periodSize=30"
	summary := totalRow(x.report(t, "/api/v1/reports/aged-payables"+q))
	byContact := totalRow(x.report(t, "/api/v1/reports/aged-payables-by-contact"+q))
	require.NotEmpty(t, summary)
	assert.Equal(t, summary, byContact)

	for _, bad := range []string{"0", "-5", "x", "367"} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/reports/aged-payables?periodSize="+bad, nil)
		req.Header.Set("Authorization", "Bearer "+x.h.token)
		req.Header.Set("Xero-Tenant-Id", x.orgID.String())
		resp, err := x.h.app.Test(req, fiber.TestConfig{Timeout: 0})
		require.NoError(t, err)
		resp.Body.Close()
		assert.Equalf(t, http.StatusBadRequest, resp.StatusCode, "periodSize=%s", bad)
	}
}
