package threshold

import (
	varianceitem "github.com/hounddogai/protomap-test-golang/internal/ledgerops/variance/item"
)

func SummarizeBatchedVarianceProfilesForThreshold(items []*varianceitem.BatchedVarianceProfile) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveSettlementThresholdsFromProfile(items []*varianceitem.BatchedVarianceProfile) []*SettlementThreshold {
	out := []*SettlementThreshold{}
	for _, item := range items {
		derived := NewSettlementThreshold(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolveSettlementThreshold(item *SettlementThreshold) string {
	return varianceitem.ClassifyBatchedVarianceProfile(item.ProjectedExposure())
}
