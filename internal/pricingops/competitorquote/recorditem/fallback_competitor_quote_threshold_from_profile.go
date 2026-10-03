package recorditem

import (
	clearanceprofile "github.com/hounddogai/protomap-test-golang/internal/pricingops/clearance/profile"
)

func SummarizeClearanceProfilesForThreshold(items []*clearanceprofile.ClearanceProfile) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveFallbackCompetitorQuoteThresholdsFromProfile(items []*clearanceprofile.ClearanceProfile) []*FallbackCompetitorQuoteThreshold {
	out := []*FallbackCompetitorQuoteThreshold{}
	for _, item := range items {
		derived := NewFallbackCompetitorQuoteThreshold(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateFallbackCompetitorQuoteThreshold(item *FallbackCompetitorQuoteThreshold) string {
	return clearanceprofile.RollingClearanceSlotBucket(item.EffectiveValue())
}
