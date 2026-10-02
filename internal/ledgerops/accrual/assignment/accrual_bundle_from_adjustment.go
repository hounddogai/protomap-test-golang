package assignment

import (
	variancemapping "github.com/hounddogai/protomap-test-golang/internal/ledgerops/variance/mapping"
)

func SummarizeBatchedVarianceAdjustmentsForBundle(items []*variancemapping.BatchedVarianceAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveAccrualBundlesFromAdjustment(items []*variancemapping.BatchedVarianceAdjustment) []*AccrualBundle {
	out := []*AccrualBundle{}
	for _, item := range items {
		derived := NewAccrualBundle(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeAccrualBundle(item *AccrualBundle) string {
	return variancemapping.NormalizeVarianceMappingCode(item.Code)
}
