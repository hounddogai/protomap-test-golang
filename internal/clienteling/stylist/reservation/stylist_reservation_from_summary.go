package reservation

import (
	stylistbudget "github.com/hounddogai/protomap-test-golang/internal/clienteling/stylist/budget"
)

func SummarizeStylistSummariesForReservation(items []*stylistbudget.StylistSummary) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveStylistReservationsFromSummary(items []*stylistbudget.StylistSummary) []*StylistReservation {
	out := []*StylistReservation{}
	for _, item := range items {
		derived := NewStylistReservation(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceStylistReservation(item *StylistReservation) float64 {
	return stylistbudget.StylistSummaryWeight(4, true)
}
