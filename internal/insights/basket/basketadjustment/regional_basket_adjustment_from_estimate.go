package basketadjustment

import (
	churnchurncheckpoint "github.com/hounddogai/protomap-test-golang/internal/insights/churn/churncheckpoint"
)

func SummarizeChurnEstimatesForAdjustment(items []*churnchurncheckpoint.ChurnEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveRegionalBasketAdjustmentsFromEstimate(items []*churnchurncheckpoint.ChurnEstimate) []*RegionalBasketAdjustment {
	out := []*RegionalBasketAdjustment{}
	for _, item := range items {
		derived := NewRegionalBasketAdjustment(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolveRegionalBasketAdjustment(item *RegionalBasketAdjustment) string {
	return churnchurncheckpoint.AdaptiveChurnRollupBucket(item.WeightedExposure())
}
