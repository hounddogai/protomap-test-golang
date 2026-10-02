package plan

import (
	feeprofile "github.com/hounddogai/protomap-test-golang/internal/marketplace/fee/profile"
)

func SummarizeFeeCyclesForPlan(items []*feeprofile.FeeCycle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveFeePlansFromCycle(items []*feeprofile.FeeCycle) []*FeePlan {
	out := []*FeePlan{}
	for _, item := range items {
		derived := NewFeePlan(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeFeePlan(item *FeePlan) string {
	return feeprofile.ClassifyFeeCycle(item.AdjustedLoad())
}
