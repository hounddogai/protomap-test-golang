package mapping

import (
	commissionrule "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/rule"
)

func SummarizeGlobalCommissionForecastsForEstimate(items []*commissionrule.GlobalCommissionForecast) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DerivePendingFeeEstimatesFromForecast(items []*commissionrule.GlobalCommissionForecast) []*PendingFeeEstimate {
	out := []*PendingFeeEstimate{}
	for _, item := range items {
		derived := NewPendingFeeEstimate(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankPendingFeeEstimate(item *PendingFeeEstimate) string {
	return commissionrule.LenientCommissionRuleBucket(item.MeasuredValue())
}
