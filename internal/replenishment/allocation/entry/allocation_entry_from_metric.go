package entry

import (
	demandpolicy "github.com/hounddogai/protomap-test-golang/internal/replenishment/demand/policy"
)

func SummarizePrimaryDemandMetricsForEntry(items []*demandpolicy.PrimaryDemandMetric) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveAllocationEntriesFromMetric(items []*demandpolicy.PrimaryDemandMetric) []*AllocationEntry {
	out := []*AllocationEntry{}
	for _, item := range items {
		derived := NewAllocationEntry(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolveAllocationEntry(item *AllocationEntry) string {
	return demandpolicy.NormalizeDemandPolicyCode(item.Code)
}
