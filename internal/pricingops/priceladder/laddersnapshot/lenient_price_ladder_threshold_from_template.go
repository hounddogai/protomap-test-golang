package laddersnapshot

import (
	elasticityelasticitytemplate "github.com/hounddogai/protomap-test-golang/internal/pricingops/elasticity/elasticitytemplate"
)

func SummarizePrimaryElasticityTemplatesForThreshold(items []*elasticityelasticitytemplate.PrimaryElasticityTemplate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveLenientPriceLadderThresholdsFromTemplate(items []*elasticityelasticitytemplate.PrimaryElasticityTemplate) []*LenientPriceLadderThreshold {
	out := []*LenientPriceLadderThreshold{}
	for _, item := range items {
		derived := NewLenientPriceLadderThreshold(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileLenientPriceLadderThreshold(item *LenientPriceLadderThreshold) string {
	return elasticityelasticitytemplate.ElasticityBudgetBucket(item.EffectiveLoad())
}
