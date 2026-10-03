package segment

import (
	cohortmapping "github.com/hounddogai/protomap-test-golang/internal/insights/cohort/mapping"
)

func SummarizeCohortMappingsForPreference(items []*cohortmapping.CohortMapping) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveChurnPreferencesFromMapping(items []*cohortmapping.CohortMapping) []*ChurnPreference {
	out := []*ChurnPreference{}
	for _, item := range items {
		derived := NewChurnPreference(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveChurnPreference(item *ChurnPreference) string {
	return cohortmapping.NormalizeCohortMappingCode(item.Code)
}
