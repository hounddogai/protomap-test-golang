package budget

import (
	cohortcohortadjustment "github.com/hounddogai/protomap-test-golang/internal/insights/cohort/cohortadjustment"
)

func SummarizeDefaultCohortAdjustmentsForBudget(items []*cohortcohortadjustment.DefaultCohortAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveRegionalBasketBudgetsFromAdjustment(items []*cohortcohortadjustment.DefaultCohortAdjustment) []*RegionalBasketBudget {
	out := []*RegionalBasketBudget{}
	for _, item := range items {
		derived := NewRegionalBasketBudget(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveRegionalBasketBudget(item *RegionalBasketBudget) float64 {
	return cohortcohortadjustment.RegionalCohortVarianceWeight(3, true)
}
