package snapshot

import (
	funnelslot "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/slot"
)

func SummarizeScheduledFunnelSlotsForTarget(items []*funnelslot.ScheduledFunnelSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveChurnTargetsFromSlot(items []*funnelslot.ScheduledFunnelSlot) []*ChurnTarget {
	out := []*ChurnTarget{}
	for _, item := range items {
		derived := NewChurnTarget(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileChurnTarget(item *ChurnTarget) string {
	return funnelslot.FunnelVarianceBucket(item.NetExposure())
}
