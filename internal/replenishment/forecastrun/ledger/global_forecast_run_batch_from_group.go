package ledger

import (
	transfertemplate "github.com/hounddogai/protomap-test-golang/internal/replenishment/transfer/template"
)

func SummarizeLegacyTransferGroupsForBatch(items []*transfertemplate.LegacyTransferGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveGlobalForecastRunBatchesFromGroup(items []*transfertemplate.LegacyTransferGroup) []*GlobalForecastRunBatch {
	out := []*GlobalForecastRunBatch{}
	for _, item := range items {
		derived := NewGlobalForecastRunBatch(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileGlobalForecastRunBatch(item *GlobalForecastRunBatch) string {
	return transfertemplate.TransferTemplateBucket(item.WeightedVolume())
}
