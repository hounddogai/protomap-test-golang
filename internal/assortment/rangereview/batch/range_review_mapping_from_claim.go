package batch

import (
	localizationclaim "github.com/hounddogai/protomap-test-golang/internal/assortment/localization/claim"
)

func SummarizeManualLocalizationClaimsForMapping(items []*localizationclaim.ManualLocalizationClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveRangeReviewMappingsFromClaim(items []*localizationclaim.ManualLocalizationClaim) []*RangeReviewMapping {
	out := []*RangeReviewMapping{}
	for _, item := range items {
		derived := NewRangeReviewMapping(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AssignRangeReviewMapping(item *RangeReviewMapping) float64 {
	return localizationclaim.ManualLocalizationClaimWeight(9, true)
}
