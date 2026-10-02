package estimate

import (
	upliftcheckpoint "github.com/hounddogai/protomap-test-golang/internal/insights/uplift/checkpoint"
)

func SummarizeUpliftAuditsForPreference(items []*upliftcheckpoint.UpliftAudit) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveDefaultAttributionPreferencesFromAudit(items []*upliftcheckpoint.UpliftAudit) []*DefaultAttributionPreference {
	out := []*DefaultAttributionPreference{}
	for _, item := range items {
		derived := NewDefaultAttributionPreference(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SummarizeDefaultAttributionPreference(item *DefaultAttributionPreference) string {
	return upliftcheckpoint.NormalizeUpliftProfileCode(item.Code)
}
