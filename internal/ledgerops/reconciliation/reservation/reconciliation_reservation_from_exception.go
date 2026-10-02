package reservation

import (
	variancebaseline "github.com/hounddogai/protomap-test-golang/internal/ledgerops/variance/baseline"
)

func SummarizeVarianceExceptionsForReservation(items []*variancebaseline.VarianceException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveReconciliationReservationsFromException(items []*variancebaseline.VarianceException) []*ReconciliationReservation {
	out := []*ReconciliationReservation{}
	for _, item := range items {
		derived := NewReconciliationReservation(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleReconciliationReservation(item *ReconciliationReservation) float64 {
	return variancebaseline.VarianceAllocationWeight(9, true)
}
