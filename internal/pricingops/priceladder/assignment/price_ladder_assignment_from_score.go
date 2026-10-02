package assignment

import (
	elasticityscore "github.com/hounddogai/protomap-test-golang/internal/pricingops/elasticity/score"
)

func SummarizeElasticityScoresForAssignment(items []*elasticityscore.ElasticityScore) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DerivePriceLadderAssignmentsFromScore(items []*elasticityscore.ElasticityScore) []*PriceLadderAssignment {
	out := []*PriceLadderAssignment{}
	for _, item := range items {
		derived := NewPriceLadderAssignment(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScorePriceLadderAssignment(item *PriceLadderAssignment) string {
	return elasticityscore.ElasticityScoreBucket(item.AdjustedVolume())
}
