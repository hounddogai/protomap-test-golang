package exception

import (
	buyboxprofile "github.com/hounddogai/protomap-test-golang/internal/marketplace/buybox/profile"
)

func SummarizeBuyBoxPreferencesForRollup(items []*buyboxprofile.BuyBoxPreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveSellerTierRollupsFromPreference(items []*buyboxprofile.BuyBoxPreference) []*SellerTierRollup {
	out := []*SellerTierRollup{}
	for _, item := range items {
		derived := NewSellerTierRollup(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchSellerTierRollup(item *SellerTierRollup) string {
	return buyboxprofile.ClassifyBuyBoxClaim(item.WeightedLoad())
}
