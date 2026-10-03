package plan

import (
	stylistbudget "github.com/hounddogai/protomap-test-golang/internal/clienteling/stylist/budget"
)

func SummarizeStylistBudgetsForGroup(items []*stylistbudget.StylistBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DerivePreferenceGroupsFromBudget(items []*stylistbudget.StylistBudget) []*PreferenceGroup {
	out := []*PreferenceGroup{}
	for _, item := range items {
		derived := NewPreferenceGroup(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyPreferenceGroup(item *PreferenceGroup) string {
	return stylistbudget.NormalizeStylistBudgetCode(item.Code)
}
