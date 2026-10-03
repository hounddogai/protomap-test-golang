package overrideitem

import (
	funnelagreement "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/agreement"
)

func SummarizeTieredFunnelLedgersForSnapshot(items []*funnelagreement.TieredFunnelLedger) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveBatchedAttributionSnapshotsFromLedger(items []*funnelagreement.TieredFunnelLedger) []*BatchedAttributionSnapshot {
	out := []*BatchedAttributionSnapshot{}
	for _, item := range items {
		derived := NewBatchedAttributionSnapshot(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveBatchedAttributionSnapshot(item *BatchedAttributionSnapshot) string {
	return funnelagreement.NormalizeFunnelSummaryCode(item.Code)
}
