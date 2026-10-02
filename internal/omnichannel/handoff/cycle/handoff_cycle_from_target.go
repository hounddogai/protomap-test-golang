package cycle

import (
	clickreservetarget "github.com/hounddogai/protomap-test-golang/internal/omnichannel/clickreserve/target"
)

func SummarizeClickReserveTargetsForCycle(items []*clickreservetarget.ClickReserveTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveHandoffCyclesFromTarget(items []*clickreservetarget.ClickReserveTarget) []*HandoffCycle {
	out := []*HandoffCycle{}
	for _, item := range items {
		derived := NewHandoffCycle(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveHandoffCycle(item *HandoffCycle) string {
	return clickreservetarget.ClassifyClickReserveTarget(item.AdjustedVolume())
}
