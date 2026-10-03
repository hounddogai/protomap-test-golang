package remittanceadjustment

import (
	variancesegment "github.com/hounddogai/protomap-test-golang/internal/ledgerops/variance/segment"
)

func SummarizeGlobalVarianceQuotasForAdjustment(items []*variancesegment.GlobalVarianceQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveFallbackRemittanceAdjustmentsFromQuota(items []*variancesegment.GlobalVarianceQuota) []*FallbackRemittanceAdjustment {
	out := []*FallbackRemittanceAdjustment{}
	for _, item := range items {
		derived := NewFallbackRemittanceAdjustment(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeFallbackRemittanceAdjustment(item *FallbackRemittanceAdjustment) float64 {
	return variancesegment.CappedVarianceSegmentWeight(5, true)
}
