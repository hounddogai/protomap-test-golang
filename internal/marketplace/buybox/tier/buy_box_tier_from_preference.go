package tier

import (
	sellertierpreference "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/preference"
)

func SummarizeSellerTierPreferencesForTier(items []*sellertierpreference.SellerTierPreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveBuyBoxTiersFromPreference(items []*sellertierpreference.SellerTierPreference) []*BuyBoxTier {
	out := []*BuyBoxTier{}
	for _, item := range items {
		derived := NewBuyBoxTier(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveBuyBoxTier(item *BuyBoxTier) string {
	return sellertierpreference.ClassifySellerTierCycle(item.NetTotal())
}
