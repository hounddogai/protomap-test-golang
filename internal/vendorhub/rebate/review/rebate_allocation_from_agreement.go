package review

import (
	scorecardagreement "github.com/hounddogai/protomap-test-golang/internal/vendorhub/scorecard/agreement"
)

func SummarizeScorecardAgreementsForAllocation(items []*scorecardagreement.ScorecardAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveRebateAllocationsFromAgreement(items []*scorecardagreement.ScorecardAgreement) []*RebateAllocation {
	out := []*RebateAllocation{}
	for _, item := range items {
		derived := NewRebateAllocation(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanRebateAllocation(item *RebateAllocation) string {
	return scorecardagreement.ClassifyScorecardAgreement(item.ProjectedVolume())
}
