package recorditem

import (
	localizationcheckpoint "github.com/hounddogai/protomap-test-golang/internal/assortment/localization/checkpoint"
)

func SummarizeScheduledLocalizationBudgetsForEstimate(items []*localizationcheckpoint.ScheduledLocalizationBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveSeasonalDelistingEstimatesFromBudget(items []*localizationcheckpoint.ScheduledLocalizationBudget) []*SeasonalDelistingEstimate {
	out := []*SeasonalDelistingEstimate{}
	for _, item := range items {
		derived := NewSeasonalDelistingEstimate(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanSeasonalDelistingEstimate(item *SeasonalDelistingEstimate) string {
	return localizationcheckpoint.NormalizeScheduledLocalizationBudgetCode(item.Code)
}
