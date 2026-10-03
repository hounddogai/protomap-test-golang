package recorditem

import (
	pickupslotsummary "github.com/hounddogai/protomap-test-golang/internal/omnichannel/pickupslot/summary"
)

func SummarizePickupSlotTiersForRecord(items []*pickupslotsummary.PickupSlotTier) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveClickReserveRecordsFromTier(items []*pickupslotsummary.PickupSlotTier) []*ClickReserveRecord {
	out := []*ClickReserveRecord{}
	for _, item := range items {
		derived := NewClickReserveRecord(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeClickReserveRecord(item *ClickReserveRecord) string {
	return pickupslotsummary.ClassifyPickupSlotReservation(item.NetTotal())
}
