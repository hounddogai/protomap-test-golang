package rule

import (
	facingtemplate "github.com/hounddogai/protomap-test-golang/internal/assortment/facing/template"
)

func SummarizeFacingPreferencesForRule(items []*facingtemplate.FacingPreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DerivePlanogramRulesFromPreference(items []*facingtemplate.FacingPreference) []*PlanogramRule {
	out := []*PlanogramRule{}
	for _, item := range items {
		derived := NewPlanogramRule(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectPlanogramRule(item *PlanogramRule) string {
	return facingtemplate.ClassifyFacingOverride(item.AdjustedExposure())
}
