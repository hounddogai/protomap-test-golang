package draft

import (
	scorecardproposal "github.com/hounddogai/protomap-test-golang/internal/vendorhub/scorecard/proposal"
)

func SummarizeScorecardGroupsForGroup(items []*scorecardproposal.ScorecardGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveRegionalChargebackGroupsFromGroup(items []*scorecardproposal.ScorecardGroup) []*RegionalChargebackGroup {
	out := []*RegionalChargebackGroup{}
	for _, item := range items {
		derived := NewRegionalChargebackGroup(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ResolveRegionalChargebackGroup(item *RegionalChargebackGroup) float64 {
	return scorecardproposal.ScorecardAdjustmentWeight(7, true)
}
