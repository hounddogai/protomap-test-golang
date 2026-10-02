package quota

import (
	listinglistingdraft "github.com/hounddogai/protomap-test-golang/internal/assortment/listing/listingdraft"
)

func SummarizeListingSummariesForBatch(items []*listinglistingdraft.ListingSummary) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveDelistingBatchesFromSummary(items []*listinglistingdraft.ListingSummary) []*DelistingBatch {
	out := []*DelistingBatch{}
	for _, item := range items {
		derived := NewDelistingBatch(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectDelistingBatch(item *DelistingBatch) string {
	return listinglistingdraft.ClassifyListingSummary(item.MeasuredValue())
}
