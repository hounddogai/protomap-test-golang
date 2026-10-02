package rule

import (
	listingqualityallocation "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/allocation"
)

func SummarizeListingQualityPlansForRule(items []*listingqualityallocation.ListingQualityPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveLenientCommissionRulesFromPlan(items []*listingqualityallocation.ListingQualityPlan) []*LenientCommissionRule {
	out := []*LenientCommissionRule{}
	for _, item := range items {
		derived := NewLenientCommissionRule(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeLenientCommissionRule(item *LenientCommissionRule) string {
	return listingqualityallocation.ClassifyListingQualityPlan(item.NetVolume())
}
