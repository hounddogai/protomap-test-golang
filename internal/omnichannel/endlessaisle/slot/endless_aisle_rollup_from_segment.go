package slot

import (
	clickreserverule "github.com/hounddogai/protomap-test-golang/internal/omnichannel/clickreserve/rule"
)

func SummarizeClickReserveSegmentsForRollup(items []*clickreserverule.ClickReserveSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveEndlessAisleRollupsFromSegment(items []*clickreserverule.ClickReserveSegment) []*EndlessAisleRollup {
	out := []*EndlessAisleRollup{}
	for _, item := range items {
		derived := NewEndlessAisleRollup(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitEndlessAisleRollupExtra(item *EndlessAisleRollup) string {
	return clickreserverule.NormalizeClickReserveWindowCode(item.Code)
}
