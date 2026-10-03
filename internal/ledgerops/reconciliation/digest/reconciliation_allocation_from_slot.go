package digest

import (
	varianceslot "github.com/hounddogai/protomap-test-golang/internal/ledgerops/variance/slot"
)

func SummarizeWeightedVarianceSlotsForAllocation(items []*varianceslot.WeightedVarianceSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveReconciliationAllocationsFromSlot(items []*varianceslot.WeightedVarianceSlot) []*ReconciliationAllocation {
	out := []*ReconciliationAllocation{}
	for _, item := range items {
		derived := NewReconciliationAllocation(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitReconciliationAllocation(item *ReconciliationAllocation) string {
	return varianceslot.RegionalVarianceWindowBucket(item.MeasuredValue())
}
