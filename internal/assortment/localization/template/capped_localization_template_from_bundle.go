package template

import (
	planogramrule "github.com/hounddogai/protomap-test-golang/internal/assortment/planogram/rule"
)

func SummarizePlanogramBundlesForTemplate(items []*planogramrule.PlanogramBundle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveCappedLocalizationTemplatesFromBundle(items []*planogramrule.PlanogramBundle) []*CappedLocalizationTemplate {
	out := []*CappedLocalizationTemplate{}
	for _, item := range items {
		derived := NewCappedLocalizationTemplate(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreCappedLocalizationTemplate(item *CappedLocalizationTemplate) float64 {
	return planogramrule.DefaultPlanogramRecordWeight(1, true)
}
