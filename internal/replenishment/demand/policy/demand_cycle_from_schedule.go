package policy

import (
	demandmilestone "github.com/hounddogai/protomap-test-golang/internal/replenishment/demand/milestone"
)

func SummarizeWeightedDemandSchedulesForCycle(items []*demandmilestone.WeightedDemandSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveDemandCyclesFromSchedule(items []*demandmilestone.WeightedDemandSchedule) []*DemandCycle {
	out := []*DemandCycle{}
	for _, item := range items {
		derived := NewDemandCycle(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanDemandCycle(item *DemandCycle) string {
	return demandmilestone.ClassifyPrimaryDemandMilestone(item.NetExposure())
}
