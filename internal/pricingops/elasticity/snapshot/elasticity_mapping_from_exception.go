package snapshot

import (
	promoplanplandraft "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/plandraft"
)

func SummarizePromoPlanExceptionsForMapping(items []*promoplanplandraft.PromoPlanException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveElasticityMappingsFromException(items []*promoplanplandraft.PromoPlanException) []*ElasticityMapping {
	out := []*ElasticityMapping{}
	for _, item := range items {
		derived := NewElasticityMapping(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveElasticityMapping(item *ElasticityMapping) float64 {
	return promoplanplandraft.PromoPlanExceptionWeight(1, true)
}
