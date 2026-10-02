package entry

import (
	delistingtier "github.com/hounddogai/protomap-test-golang/internal/assortment/delisting/tier"
)

func SummarizeDelistingGroupsForAllocation(items []*delistingtier.DelistingGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveDelistingAllocationsFromGroup(items []*delistingtier.DelistingGroup) []*DelistingAllocation {
	out := []*DelistingAllocation{}
	for _, item := range items {
		derived := NewDelistingAllocation(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleDelistingAllocation(item *DelistingAllocation) string {
	return delistingtier.DelistingClaimBucket(item.MeasuredValue())
}
