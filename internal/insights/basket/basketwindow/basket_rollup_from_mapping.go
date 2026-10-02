package basketwindow

import (
	cohortmapping "github.com/hounddogai/protomap-test-golang/internal/insights/cohort/mapping"
)

func SummarizeCohortMappingsForRollup(items []*cohortmapping.CohortMapping) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveBasketRollupsFromMapping(items []*cohortmapping.CohortMapping) []*BasketRollup {
	out := []*BasketRollup{}
	for _, item := range items {
		derived := NewBasketRollup(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateBasketRollup(item *BasketRollup) string {
	return cohortmapping.ClassifyCohortMapping(item.ProjectedVolume())
}
