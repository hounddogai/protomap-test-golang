package drawermilestone

import (
	handoverscore "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/score"
)

func SummarizeHandoverScoresForOverride(items []*handoverscore.HandoverScore) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveLegacyCashDrawerOverridesFromScore(items []*handoverscore.HandoverScore) []*LegacyCashDrawerOverride {
	out := []*LegacyCashDrawerOverride{}
	for _, item := range items {
		derived := NewLegacyCashDrawerOverride(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyLegacyCashDrawerOverride(item *LegacyCashDrawerOverride) string {
	return handoverscore.HandoverScoreBucket(item.AdjustedValue())
}
