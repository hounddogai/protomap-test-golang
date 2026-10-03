package clearancesummary

import (
	clearancerequest "github.com/hounddogai/protomap-test-golang/internal/pricingops/clearance/request"
)

func SummarizeClearanceScoresForSummary(items []*clearancerequest.ClearanceScore) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveTieredClearanceSummariesFromScore(items []*clearancerequest.ClearanceScore) []*TieredClearanceSummary {
	out := []*TieredClearanceSummary{}
	for _, item := range items {
		derived := NewTieredClearanceSummary(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectTieredClearanceSummary(item *TieredClearanceSummary) string {
	return clearancerequest.ClearanceRequestBucket(item.NetValue())
}
