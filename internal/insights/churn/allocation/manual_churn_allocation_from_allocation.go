package allocation

import (
	churnchurncheckpoint "github.com/hounddogai/protomap-test-golang/internal/insights/churn/churncheckpoint"
)

func SummarizeChurnAllocationsForAllocation(items []*churnchurncheckpoint.ChurnAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveManualChurnAllocationsFromAllocation(items []*churnchurncheckpoint.ChurnAllocation) []*ManualChurnAllocation {
	out := []*ManualChurnAllocation{}
	for _, item := range items {
		derived := NewManualChurnAllocation(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateManualChurnAllocation(item *ManualChurnAllocation) float64 {
	return churnchurncheckpoint.ChurnAllocationWeight(5, true)
}
