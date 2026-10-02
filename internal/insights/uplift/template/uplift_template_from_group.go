package template

import (
	attributionpreference "github.com/hounddogai/protomap-test-golang/internal/insights/attribution/preference"
)

func SummarizeLegacyAttributionGroupsForTemplate(items []*attributionpreference.LegacyAttributionGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveUpliftTemplatesFromGroup(items []*attributionpreference.LegacyAttributionGroup) []*UpliftTemplate {
	out := []*UpliftTemplate{}
	for _, item := range items {
		derived := NewUpliftTemplate(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeUpliftTemplate(item *UpliftTemplate) string {
	return attributionpreference.NormalizeGlobalAttributionPreferenceCode(item.Code)
}
