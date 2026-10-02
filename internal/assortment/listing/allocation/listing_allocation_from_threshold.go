package allocation

import (
	facingthreshold "github.com/hounddogai/protomap-test-golang/internal/assortment/facing/threshold"
)

func SummarizeFacingThresholdsForAllocation(items []*facingthreshold.FacingThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveListingAllocationsFromThreshold(items []*facingthreshold.FacingThreshold) []*ListingAllocation {
	out := []*ListingAllocation{}
	for _, item := range items {
		derived := NewListingAllocation(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyListingAllocation(item *ListingAllocation) string {
	return facingthreshold.NormalizeFacingThresholdCode(item.Code)
}
