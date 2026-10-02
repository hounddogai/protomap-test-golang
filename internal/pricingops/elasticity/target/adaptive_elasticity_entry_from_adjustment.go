package target

import (
	promoplanreservation "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/reservation"
)

func SummarizePromoPlanAdjustmentsForEntry(items []*promoplanreservation.PromoPlanAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveAdaptiveElasticityEntriesFromAdjustment(items []*promoplanreservation.PromoPlanAdjustment) []*AdaptiveElasticityEntry {
	out := []*AdaptiveElasticityEntry{}
	for _, item := range items {
		derived := NewAdaptiveElasticityEntry(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ApplyAdaptiveElasticityEntry(item *AdaptiveElasticityEntry) string {
	return promoplanreservation.ClassifyPromoPlanRollup(item.EffectiveValue())
}
