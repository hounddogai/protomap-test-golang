package summary

import (
	delistingrule "github.com/hounddogai/protomap-test-golang/internal/assortment/delisting/rule"
)

func SummarizePendingDelistingRulesForForecast(items []*delistingrule.PendingDelistingRule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DerivePlanogramForecastsFromRule(items []*delistingrule.PendingDelistingRule) []*PlanogramForecast {
	out := []*PlanogramForecast{}
	for _, item := range items {
		derived := NewPlanogramForecast(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SplitPlanogramForecast(item *PlanogramForecast) float64 {
	return delistingrule.PendingDelistingRuleWeight(6, true)
}
