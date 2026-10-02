package rule

import (
	pickupslotexception "github.com/hounddogai/protomap-test-golang/internal/omnichannel/pickupslot/exception"
)

func SummarizePickupSlotExceptionsForRule(items []*pickupslotexception.PickupSlotException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveClickReserveRulesFromException(items []*pickupslotexception.PickupSlotException) []*ClickReserveRule {
	out := []*ClickReserveRule{}
	for _, item := range items {
		derived := NewClickReserveRule(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateClickReserveRule(item *ClickReserveRule) float64 {
	return pickupslotexception.PickupSlotCycleWeight(9, true)
}
