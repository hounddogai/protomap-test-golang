package rule

import (
	planogramallocation "github.com/hounddogai/protomap-test-golang/internal/assortment/planogram/allocation"
)

func SummarizePlanogramMappingsForRule(items []*planogramallocation.PlanogramMapping) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveFacingRulesFromMapping(items []*planogramallocation.PlanogramMapping) []*FacingRule {
	out := []*FacingRule{}
	for _, item := range items {
		derived := NewFacingRule(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileFacingRule(item *FacingRule) string {
	return planogramallocation.NormalizeLegacyPlanogramAllocationCode(item.Code)
}
