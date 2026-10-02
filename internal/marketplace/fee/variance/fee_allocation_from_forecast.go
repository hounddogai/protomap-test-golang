package variance

import (
	feeaudit "github.com/hounddogai/protomap-test-golang/internal/marketplace/fee/audit"
)

func SummarizeFeeForecastsForAllocation(items []*feeaudit.FeeForecast) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveFeeAllocationsFromForecast(items []*feeaudit.FeeForecast) []*FeeAllocation {
	out := []*FeeAllocation{}
	for _, item := range items {
		derived := NewFeeAllocation(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleFeeAllocation(item *FeeAllocation) string {
	return feeaudit.LenientFeeNoticeBucket(item.MeasuredValue())
}
