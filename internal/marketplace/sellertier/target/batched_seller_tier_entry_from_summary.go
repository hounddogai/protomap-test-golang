package target

import (
	buyboxboxsummary "github.com/hounddogai/protomap-test-golang/internal/marketplace/buybox/boxsummary"
)

func SummarizeDefaultBuyBoxSummariesForEntry(items []*buyboxboxsummary.DefaultBuyBoxSummary) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveBatchedSellerTierEntriesFromSummary(items []*buyboxboxsummary.DefaultBuyBoxSummary) []*BatchedSellerTierEntry {
	out := []*BatchedSellerTierEntry{}
	for _, item := range items {
		derived := NewBatchedSellerTierEntry(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchBatchedSellerTierEntry(item *BatchedSellerTierEntry) string {
	return buyboxboxsummary.ClassifyRollingBuyBoxCycle(item.MeasuredValue())
}
