package window

import (
	localizationplan "github.com/hounddogai/protomap-test-golang/internal/assortment/localization/plan"
)

func SummarizeLocalizationPlansForWindow(items []*localizationplan.LocalizationPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveRangeReviewWindowsFromPlan(items []*localizationplan.LocalizationPlan) []*RangeReviewWindow {
	out := []*RangeReviewWindow{}
	for _, item := range items {
		derived := NewRangeReviewWindow(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolveRangeReviewWindow(item *RangeReviewWindow) string {
	return localizationplan.NormalizeLocalizationPlanCode(item.Code)
}
