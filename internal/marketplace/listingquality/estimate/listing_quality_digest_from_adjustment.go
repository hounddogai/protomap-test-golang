package estimate

import (
	feegroup "github.com/hounddogai/protomap-test-golang/internal/marketplace/fee/group"
)

func SummarizeFeeAdjustmentsForDigest(items []*feegroup.FeeAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveListingQualityDigestsFromAdjustment(items []*feegroup.FeeAdjustment) []*ListingQualityDigest {
	out := []*ListingQualityDigest{}
	for _, item := range items {
		derived := NewListingQualityDigest(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitListingQualityDigest(item *ListingQualityDigest) float64 {
	return feegroup.FeeMappingWeight(5, true)
}
