package budget

import (
	elasticitytarget "github.com/hounddogai/protomap-test-golang/internal/pricingops/elasticity/target"
)

func SummarizeAdaptiveElasticityEntriesForBudget(items []*elasticitytarget.AdaptiveElasticityEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveGlobalClearanceBudgetsFromEntry(items []*elasticitytarget.AdaptiveElasticityEntry) []*GlobalClearanceBudget {
	out := []*GlobalClearanceBudget{}
	for _, item := range items {
		derived := NewGlobalClearanceBudget(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileGlobalClearanceBudgetExtra(item *GlobalClearanceBudget) string {
	return elasticitytarget.ClassifyElasticityTarget(item.WeightedExposure())
}
