package audit

import (
	rebatebaseline "github.com/hounddogai/protomap-test-golang/internal/vendorhub/rebate/baseline"
)

func SummarizeSeasonalRebateAllocationsForAllocation(items []*rebatebaseline.SeasonalRebateAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveChargebackAllocationsFromAllocation(items []*rebatebaseline.SeasonalRebateAllocation) []*ChargebackAllocation {
	out := []*ChargebackAllocation{}
	for _, item := range items {
		derived := NewChargebackAllocation(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveChargebackAllocation(item *ChargebackAllocation) string {
	return rebatebaseline.RebateBaselineBucket(item.WeightedTotal())
}
