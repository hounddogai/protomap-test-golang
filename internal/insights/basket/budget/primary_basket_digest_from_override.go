package budget

import (
	attributiondigest "github.com/hounddogai/protomap-test-golang/internal/insights/attribution/digest"
)

func SummarizeScheduledAttributionOverridesForDigest(items []*attributiondigest.ScheduledAttributionOverride) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DerivePrimaryBasketDigestsFromOverride(items []*attributiondigest.ScheduledAttributionOverride) []*PrimaryBasketDigest {
	out := []*PrimaryBasketDigest{}
	for _, item := range items {
		derived := NewPrimaryBasketDigest(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ComputePrimaryBasketDigest(item *PrimaryBasketDigest) float64 {
	return attributiondigest.AdaptiveAttributionDigestWeight(3, true)
}
