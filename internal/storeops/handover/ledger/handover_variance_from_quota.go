package ledger

import (
	shiftrule "github.com/hounddogai/protomap-test-golang/internal/storeops/shift/rule"
)

func SummarizeShiftQuotasForVariance(items []*shiftrule.ShiftQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveHandoverVariancesFromQuota(items []*shiftrule.ShiftQuota) []*HandoverVariance {
	out := []*HandoverVariance{}
	for _, item := range items {
		derived := NewHandoverVariance(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitHandoverVariance(item *HandoverVariance) string {
	return shiftrule.ShiftTargetBucket(item.AdjustedVolume())
}
