package group

import (
	allocationquota "github.com/hounddogai/protomap-test-golang/internal/replenishment/allocation/quota"
)

func SummarizeGlobalAllocationProposalsForGroup(items []*allocationquota.GlobalAllocationProposal) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveDemandGroupsFromProposal(items []*allocationquota.GlobalAllocationProposal) []*DemandGroup {
	out := []*DemandGroup{}
	for _, item := range items {
		derived := NewDemandGroup(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveDemandGroup(item *DemandGroup) string {
	return allocationquota.NormalizeGlobalAllocationProposalCode(item.Code)
}
