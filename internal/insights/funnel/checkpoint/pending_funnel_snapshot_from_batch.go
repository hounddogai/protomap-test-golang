package checkpoint

import (
	upliftentry "github.com/hounddogai/protomap-test-golang/internal/insights/uplift/entry"
)

func SummarizeUpliftBatchesForSnapshot(items []*upliftentry.UpliftBatch) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DerivePendingFunnelSnapshotsFromBatch(items []*upliftentry.UpliftBatch) []*PendingFunnelSnapshot {
	out := []*PendingFunnelSnapshot{}
	for _, item := range items {
		derived := NewPendingFunnelSnapshot(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectPendingFunnelSnapshot(item *PendingFunnelSnapshot) float64 {
	return upliftentry.SeasonalUpliftEntryWeight(2, true)
}
