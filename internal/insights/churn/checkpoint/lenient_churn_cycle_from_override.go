package checkpoint

import (
	funneloverrideitem "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/overrideitem"
)

func SummarizeFunnelOverridesForCycle(items []*funneloverrideitem.FunnelOverride) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveLenientChurnCyclesFromOverride(items []*funneloverrideitem.FunnelOverride) []*LenientChurnCycle {
	out := []*LenientChurnCycle{}
	for _, item := range items {
		derived := NewLenientChurnCycle(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitLenientChurnCycle(item *LenientChurnCycle) float64 {
	return funneloverrideitem.FunnelQuotaWeight(2, true)
}
