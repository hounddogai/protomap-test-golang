package overrideitem

import (
	attributionbundle "github.com/hounddogai/protomap-test-golang/internal/insights/attribution/bundle"
)

func SummarizeAttributionBundlesForEstimate(items []*attributionbundle.AttributionBundle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveAttributionEstimatesFromBundle(items []*attributionbundle.AttributionBundle) []*AttributionEstimate {
	out := []*AttributionEstimate{}
	for _, item := range items {
		derived := NewAttributionEstimate(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignAttributionEstimate(item *AttributionEstimate) string {
	return attributionbundle.LenientAttributionForecastBucket(item.AdjustedLoad())
}
