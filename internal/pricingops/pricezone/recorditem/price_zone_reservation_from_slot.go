package recorditem

import (
	clearancerecorditem "github.com/hounddogai/protomap-test-golang/internal/pricingops/clearance/recorditem"
)

func SummarizeClearanceSlotsForReservation(items []*clearancerecorditem.ClearanceSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DerivePriceZoneReservationsFromSlot(items []*clearancerecorditem.ClearanceSlot) []*PriceZoneReservation {
	out := []*PriceZoneReservation{}
	for _, item := range items {
		derived := NewPriceZoneReservation(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DerivePriceZoneReservation(item *PriceZoneReservation) float64 {
	return clearancerecorditem.ClearanceRecordWeight(8, true)
}
