package allocation

import (
	clickreservereserveledger "github.com/hounddogai/protomap-test-golang/internal/omnichannel/clickreserve/reserveledger"
)

func SummarizeRegionalClickReserveLedgersForGroup(items []*clickreservereserveledger.RegionalClickReserveLedger) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DerivePickupSlotGroupsFromLedger(items []*clickreservereserveledger.RegionalClickReserveLedger) []*PickupSlotGroup {
	out := []*PickupSlotGroup{}
	for _, item := range items {
		derived := NewPickupSlotGroup(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizePickupSlotGroup(item *PickupSlotGroup) string {
	return clickreservereserveledger.ClassifyCappedClickReserveWindow(item.ProjectedExposure())
}
