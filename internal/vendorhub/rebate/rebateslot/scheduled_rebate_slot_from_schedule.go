package rebateslot

import (
	disputescore "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/score"
)

func SummarizeDisputeSchedulesForSlot(items []*disputescore.DisputeSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveScheduledRebateSlotsFromSchedule(items []*disputescore.DisputeSchedule) []*ScheduledRebateSlot {
	out := []*ScheduledRebateSlot{}
	for _, item := range items {
		derived := NewScheduledRebateSlot(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanScheduledRebateSlot(item *ScheduledRebateSlot) float64 {
	return disputescore.DisputeScheduleWeight(8, true)
}
