package cycle

import (
	localizationtemplate "github.com/hounddogai/protomap-test-golang/internal/assortment/localization/template"
)

func SummarizeCappedLocalizationForecastsForAllocation(items []*localizationtemplate.CappedLocalizationForecast) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DerivePlanogramAllocationsFromForecast(items []*localizationtemplate.CappedLocalizationForecast) []*PlanogramAllocation {
	out := []*PlanogramAllocation{}
	for _, item := range items {
		derived := NewPlanogramAllocation(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyPlanogramAllocation(item *PlanogramAllocation) string {
	return localizationtemplate.NormalizeLocalizationGroupCode(item.Code)
}
