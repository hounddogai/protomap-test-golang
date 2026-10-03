package rollup

import (
	variancereview "github.com/hounddogai/protomap-test-golang/internal/ledgerops/variance/review"
)

func SummarizeVarianceItemsForSummary(items []*variancereview.VarianceItem) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveRegionalRemittanceSummariesFromItem(items []*variancereview.VarianceItem) []*RegionalRemittanceSummary {
	out := []*RegionalRemittanceSummary{}
	for _, item := range items {
		derived := NewRegionalRemittanceSummary(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileRegionalRemittanceSummary(item *RegionalRemittanceSummary) string {
	return variancereview.VarianceItemBucket(item.EffectiveVolume())
}
