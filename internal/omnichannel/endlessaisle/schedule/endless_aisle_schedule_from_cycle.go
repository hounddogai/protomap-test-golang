package schedule

import (
	pickupslotexception "github.com/hounddogai/protomap-test-golang/internal/omnichannel/pickupslot/exception"
)

func SummarizePickupSlotCyclesForSchedule(items []*pickupslotexception.PickupSlotCycle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveEndlessAisleSchedulesFromCycle(items []*pickupslotexception.PickupSlotCycle) []*EndlessAisleSchedule {
	out := []*EndlessAisleSchedule{}
	for _, item := range items {
		derived := NewEndlessAisleSchedule(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceEndlessAisleSchedule(item *EndlessAisleSchedule) float64 {
	return pickupslotexception.PickupSlotCycleWeight(9, true)
}
