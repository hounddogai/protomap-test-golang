package quota

import (
	delistingentry "github.com/hounddogai/protomap-test-golang/internal/assortment/delisting/entry"
)

func SummarizeDelistingNoticesForBatch(items []*delistingentry.DelistingNotice) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveDelistingBatchesFromNotice(items []*delistingentry.DelistingNotice) []*DelistingBatch {
	out := []*DelistingBatch{}
	for _, item := range items {
		derived := NewDelistingBatch(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleDelistingBatch(item *DelistingBatch) float64 {
	return delistingentry.DelistingEntryWeight(6, true)
}
