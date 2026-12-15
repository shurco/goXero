package repository

import (
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
)

// A bank account in credit is an asset; an overdrawn one is a liability of the
// same size. The comparative column decides for itself, so an account that was in
// credit and is now overdrawn stands on both sides and no figure is lost.
func TestSplitOverdraft(t *testing.T) {
	d := decimal.RequireFromString
	cases := []struct {
		name                       string
		amount, comparative        string
		assetAmt, assetCmp         string
		liabilityAmt, liabilityCmp string // "" = no liability line
	}{
		{"in credit", "100", "50", "100", "50", "", ""},
		{"overdrawn", "-65.08", "-10", "0", "0", "65.08", "10"},
		{"in credit then overdrawn", "-65.08", "3031.13", "0", "3031.13", "65.08", "0"},
		{"overdrawn then in credit", "20", "-5", "20", "0", "0", "5"},
		{"empty", "0", "0", "0", "0", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			asset, liability := splitOverdraft(BalanceSheetRow{Amount: d(tc.amount)}, d(tc.comparative), true)
			assert.Equal(t, tc.assetAmt, asset.Amount.String())
			assert.Equal(t, tc.assetCmp, asset.Comparative.String())
			if tc.liabilityAmt == "" {
				assert.Nil(t, liability)
				return
			}
			assert.Equal(t, tc.liabilityAmt, liability.Amount.String())
			assert.Equal(t, tc.liabilityCmp, liability.Comparative.String())
		})
	}

	t.Run("no comparative column", func(t *testing.T) {
		asset, liability := splitOverdraft(BalanceSheetRow{Amount: d("-1")}, decimal.Zero, false)
		assert.Nil(t, asset.Comparative)
		assert.Nil(t, liability.Comparative)
	})
}
