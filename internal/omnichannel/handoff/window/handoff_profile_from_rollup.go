package window

import (
	curbsidemetric "github.com/hounddogai/protomap-test-golang/internal/omnichannel/curbside/metric"
)

func SummarizeRegionalCurbsideRollupsForProfile(items []*curbsidemetric.RegionalCurbsideRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveHandoffProfilesFromRollup(items []*curbsidemetric.RegionalCurbsideRollup) []*HandoffProfile {
	out := []*HandoffProfile{}
	for _, item := range items {
		derived := NewHandoffProfile(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanHandoffProfile(item *HandoffProfile) string {
	return curbsidemetric.ClassifyCurbsideBaseline(item.WeightedTotal())
}
