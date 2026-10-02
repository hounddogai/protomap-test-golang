package slot

import (
	upliftmilestone "github.com/hounddogai/protomap-test-golang/internal/insights/uplift/milestone"
)

func SummarizeUpliftOverridesForPreference(items []*upliftmilestone.UpliftOverride) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveLenientFunnelPreferencesFromOverride(items []*upliftmilestone.UpliftOverride) []*LenientFunnelPreference {
	out := []*LenientFunnelPreference{}
	for _, item := range items {
		derived := NewLenientFunnelPreference(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveLenientFunnelPreference(item *LenientFunnelPreference) string {
	return upliftmilestone.NormalizeUpliftOverrideCode(item.Code)
}
