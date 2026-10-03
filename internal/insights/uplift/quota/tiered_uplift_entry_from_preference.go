package quota

import (
	funnelpreference "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/preference"
)

func SummarizeFunnelPreferencesForEntry(items []*funnelpreference.FunnelPreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveTieredUpliftEntriesFromPreference(items []*funnelpreference.FunnelPreference) []*TieredUpliftEntry {
	out := []*TieredUpliftEntry{}
	for _, item := range items {
		derived := NewTieredUpliftEntry(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveTieredUpliftEntry(item *TieredUpliftEntry) float64 {
	return funnelpreference.FunnelPreferenceWeight(5, true)
}
