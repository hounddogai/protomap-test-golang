package profile

import (
	elasticityscore "github.com/hounddogai/protomap-test-golang/internal/pricingops/elasticity/score"
)

func SummarizeElasticityScoresForSlot(items []*elasticityscore.ElasticityScore) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveRollingClearanceSlotsFromScore(items []*elasticityscore.ElasticityScore) []*RollingClearanceSlot {
	out := []*RollingClearanceSlot{}
	for _, item := range items {
		derived := NewRollingClearanceSlot(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AssignRollingClearanceSlot(item *RollingClearanceSlot) float64 {
	return elasticityscore.ElasticityProposalWeight(1, true)
}
