package digest

import (
	attributionestimate "github.com/hounddogai/protomap-test-golang/internal/insights/attribution/estimate"
)

func SummarizeDefaultAttributionPreferencesForMapping(items []*attributionestimate.DefaultAttributionPreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveAttributionMappingsFromPreference(items []*attributionestimate.DefaultAttributionPreference) []*AttributionMapping {
	out := []*AttributionMapping{}
	for _, item := range items {
		derived := NewAttributionMapping(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleAttributionMapping(item *AttributionMapping) string {
	return attributionestimate.AttributionTierBucket(item.NetTotal())
}
