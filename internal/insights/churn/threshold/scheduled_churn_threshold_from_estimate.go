package threshold

import (
	upliftestimate "github.com/hounddogai/protomap-test-golang/internal/insights/uplift/estimate"
)

func SummarizeUpliftEstimatesForThreshold(items []*upliftestimate.UpliftEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveScheduledChurnThresholdsFromEstimate(items []*upliftestimate.UpliftEstimate) []*ScheduledChurnThreshold {
	out := []*ScheduledChurnThreshold{}
	for _, item := range items {
		derived := NewScheduledChurnThreshold(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AllocateScheduledChurnThreshold(item *ScheduledChurnThreshold) string {
	return upliftestimate.ClassifyRegionalUpliftVariance(item.WeightedExposure())
}
