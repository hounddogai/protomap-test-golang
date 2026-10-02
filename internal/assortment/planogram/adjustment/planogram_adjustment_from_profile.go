package adjustment

import (
	delistingestimate "github.com/hounddogai/protomap-test-golang/internal/assortment/delisting/estimate"
)

func SummarizeScheduledDelistingProfilesForAdjustment(items []*delistingestimate.ScheduledDelistingProfile) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DerivePlanogramAdjustmentsFromProfile(items []*delistingestimate.ScheduledDelistingProfile) []*PlanogramAdjustment {
	out := []*PlanogramAdjustment{}
	for _, item := range items {
		derived := NewPlanogramAdjustment(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergePlanogramAdjustment(item *PlanogramAdjustment) string {
	return delistingestimate.ScheduledDelistingProfileBucket(item.WeightedExposure())
}
