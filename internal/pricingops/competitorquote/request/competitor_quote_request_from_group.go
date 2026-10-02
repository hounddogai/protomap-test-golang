package request

import (
	elasticitysnapshot "github.com/hounddogai/protomap-test-golang/internal/pricingops/elasticity/snapshot"
)

func SummarizeElasticityGroupsForRequest(items []*elasticitysnapshot.ElasticityGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveCompetitorQuoteRequestsFromGroup(items []*elasticitysnapshot.ElasticityGroup) []*CompetitorQuoteRequest {
	out := []*CompetitorQuoteRequest{}
	for _, item := range items {
		derived := NewCompetitorQuoteRequest(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignCompetitorQuoteRequest(item *CompetitorQuoteRequest) string {
	return elasticitysnapshot.ElasticityMappingBucket(item.EffectiveValue())
}
