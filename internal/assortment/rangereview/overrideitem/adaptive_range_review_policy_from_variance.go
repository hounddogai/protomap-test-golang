package overrideitem

import (
	delistingvariance "github.com/hounddogai/protomap-test-golang/internal/assortment/delisting/variance"
)

func SummarizeDefaultDelistingVariancesForPolicy(items []*delistingvariance.DefaultDelistingVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveAdaptiveRangeReviewPoliciesFromVariance(items []*delistingvariance.DefaultDelistingVariance) []*AdaptiveRangeReviewPolicy {
	out := []*AdaptiveRangeReviewPolicy{}
	for _, item := range items {
		derived := NewAdaptiveRangeReviewPolicy(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyAdaptiveRangeReviewPolicyExtra(item *AdaptiveRangeReviewPolicy) string {
	return delistingvariance.NormalizeDefaultDelistingVarianceCode(item.Code)
}
