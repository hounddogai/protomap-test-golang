package summary

import (
	feeaudit "github.com/hounddogai/protomap-test-golang/internal/marketplace/fee/audit"
)

func SummarizeFeeForecastsForSummary(items []*feeaudit.FeeForecast) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveBuyBoxSummariesFromForecast(items []*feeaudit.FeeForecast) []*BuyBoxSummary {
	out := []*BuyBoxSummary{}
	for _, item := range items {
		derived := NewBuyBoxSummary(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanBuyBoxSummary(item *BuyBoxSummary) string {
	return feeaudit.ClassifyLenientFeeNotice(item.MeasuredValue())
}
