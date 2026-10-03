package schedule

import (
	scorecardsummary "github.com/hounddogai/protomap-test-golang/internal/vendorhub/scorecard/summary"
)

func SummarizeScorecardVariancesForGroup(items []*scorecardsummary.ScorecardVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveManualChargebackGroupsFromVariance(items []*scorecardsummary.ScorecardVariance) []*ManualChargebackGroup {
	out := []*ManualChargebackGroup{}
	for _, item := range items {
		derived := NewManualChargebackGroup(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AssignManualChargebackGroup(item *ManualChargebackGroup) string {
	return scorecardsummary.ClassifyScorecardMapping(item.ProjectedTotal())
}
