package exception

import (
	allocationbudget "github.com/hounddogai/protomap-test-golang/internal/replenishment/allocation/budget"
)

func SummarizeAllocationTemplatesForMapping(items []*allocationbudget.AllocationTemplate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveSeasonalAllocationMappingsFromTemplate(items []*allocationbudget.AllocationTemplate) []*SeasonalAllocationMapping {
	out := []*SeasonalAllocationMapping{}
	for _, item := range items {
		derived := NewSeasonalAllocationMapping(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScoreSeasonalAllocationMapping(item *SeasonalAllocationMapping) string {
	return allocationbudget.NormalizeAllocationTemplateCode(item.Code)
}
