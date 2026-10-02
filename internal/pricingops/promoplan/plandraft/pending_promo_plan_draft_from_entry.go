package plandraft

import (
	elasticityschedule "github.com/hounddogai/protomap-test-golang/internal/pricingops/elasticity/schedule"
)

func SummarizeWeightedElasticityEntriesForDraft(items []*elasticityschedule.WeightedElasticityEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DerivePendingPromoPlanDraftsFromEntry(items []*elasticityschedule.WeightedElasticityEntry) []*PendingPromoPlanDraft {
	out := []*PendingPromoPlanDraft{}
	for _, item := range items {
		derived := NewPendingPromoPlanDraft(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchPendingPromoPlanDraft(item *PendingPromoPlanDraft) string {
	return elasticityschedule.NormalizeElasticityProfileCode(item.Code)
}
