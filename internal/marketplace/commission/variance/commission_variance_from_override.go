package variance

import (
	listingqualityoverrideitem "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/overrideitem"
)

func SummarizeListingQualityOverridesForVariance(items []*listingqualityoverrideitem.ListingQualityOverride) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveCommissionVariancesFromOverride(items []*listingqualityoverrideitem.ListingQualityOverride) []*CommissionVariance {
	out := []*CommissionVariance{}
	for _, item := range items {
		derived := NewCommissionVariance(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SummarizeCommissionVariance(item *CommissionVariance) string {
	return listingqualityoverrideitem.ClassifyListingQualityTier(item.NetVolume())
}
