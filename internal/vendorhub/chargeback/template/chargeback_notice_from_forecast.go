package template

import (
	disputesummary "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/summary"
)

func SummarizeDisputeForecastsForNotice(items []*disputesummary.DisputeForecast) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveChargebackNoticesFromForecast(items []*disputesummary.DisputeForecast) []*ChargebackNotice {
	out := []*ChargebackNotice{}
	for _, item := range items {
		derived := NewChargebackNotice(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeChargebackNotice(item *ChargebackNotice) string {
	return disputesummary.DisputeForecastBucket(item.WeightedValue())
}
