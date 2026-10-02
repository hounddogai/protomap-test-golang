package draft

import (
	elasticityassignment "github.com/hounddogai/protomap-test-golang/internal/pricingops/elasticity/assignment"
)

func SummarizeElasticityClaimsForTarget(items []*elasticityassignment.ElasticityClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DerivePromoPlanTargetsFromClaim(items []*elasticityassignment.ElasticityClaim) []*PromoPlanTarget {
	out := []*PromoPlanTarget{}
	for _, item := range items {
		derived := NewPromoPlanTarget(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScorePromoPlanTarget(item *PromoPlanTarget) string {
	return elasticityassignment.ClassifyElasticityClaim(item.EffectiveVolume())
}
