package group

import (
	sellertiermetric "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/metric"
)

func SummarizeSellerTierSegmentsForGroup(items []*sellertiermetric.SellerTierSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveFeeGroupsFromSegment(items []*sellertiermetric.SellerTierSegment) []*FeeGroup {
	out := []*FeeGroup{}
	for _, item := range items {
		derived := NewFeeGroup(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyFeeGroup(item *FeeGroup) string {
	return sellertiermetric.ClassifyAdaptiveSellerTierVariance(item.WeightedExposure())
}
