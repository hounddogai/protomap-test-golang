package cohortbaseline

import (
	uplifttemplate "github.com/hounddogai/protomap-test-golang/internal/insights/uplift/template"
)

func SummarizeStrictUpliftRulesForBaseline(items []*uplifttemplate.StrictUpliftRule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveRegionalCohortBaselinesFromRule(items []*uplifttemplate.StrictUpliftRule) []*RegionalCohortBaseline {
	out := []*RegionalCohortBaseline{}
	for _, item := range items {
		derived := NewRegionalCohortBaseline(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankRegionalCohortBaseline(item *RegionalCohortBaseline) string {
	return uplifttemplate.ClassifyStrictUpliftRule(item.ProjectedExposure())
}
