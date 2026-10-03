package segment

import (
	accrualbaseline "github.com/hounddogai/protomap-test-golang/internal/ledgerops/accrual/baseline"
)

func SummarizeAccrualReservationsForMapping(items []*accrualbaseline.AccrualReservation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DerivePrimaryVarianceMappingsFromReservation(items []*accrualbaseline.AccrualReservation) []*PrimaryVarianceMapping {
	out := []*PrimaryVarianceMapping{}
	for _, item := range items {
		derived := NewPrimaryVarianceMapping(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalancePrimaryVarianceMapping(item *PrimaryVarianceMapping) float64 {
	return accrualbaseline.AccrualBaselineWeight(8, true)
}
