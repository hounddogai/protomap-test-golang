package target

import (
	transfersnapshot "github.com/hounddogai/protomap-test-golang/internal/replenishment/transfer/snapshot"
)

func SummarizeTransferBundlesForMetric(items []*transfersnapshot.TransferBundle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveDemandMetricsFromBundle(items []*transfersnapshot.TransferBundle) []*DemandMetric {
	out := []*DemandMetric{}
	for _, item := range items {
		derived := NewDemandMetric(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeDemandMetric(item *DemandMetric) string {
	return transfersnapshot.ClassifyLenientTransferSummary(item.NetValue())
}
