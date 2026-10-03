package plan

import (
	accrualforecast "github.com/hounddogai/protomap-test-golang/internal/ledgerops/accrual/forecast"
)

func SummarizeAccrualThresholdsForSegment(items []*accrualforecast.AccrualThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveVarianceSegmentsFromThreshold(items []*accrualforecast.AccrualThreshold) []*VarianceSegment {
	out := []*VarianceSegment{}
	for _, item := range items {
		derived := NewVarianceSegment(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankVarianceSegment(item *VarianceSegment) float64 {
	return accrualforecast.AccrualThresholdWeight(6, true)
}
