package plan

import (
	variancebaseline "github.com/hounddogai/protomap-test-golang/internal/ledgerops/variance/baseline"
)

func SummarizeVarianceAllocationsForPlan(items []*variancebaseline.VarianceAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveAccrualPlansFromAllocation(items []*variancebaseline.VarianceAllocation) []*AccrualPlan {
	out := []*AccrualPlan{}
	for _, item := range items {
		derived := NewAccrualPlan(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateAccrualPlan(item *AccrualPlan) string {
	return variancebaseline.ClassifyVarianceBaseline(item.EffectiveExposure())
}
