package bundle

import (
	transfermilestone "github.com/hounddogai/protomap-test-golang/internal/replenishment/transfer/milestone"
)

func SummarizeTransferMilestonesForProfile(items []*transfermilestone.TransferMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveOrderProposalProfilesFromMilestone(items []*transfermilestone.TransferMilestone) []*OrderProposalProfile {
	out := []*OrderProposalProfile{}
	for _, item := range items {
		derived := NewOrderProposalProfile(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankOrderProposalProfile(item *OrderProposalProfile) string {
	return transfermilestone.ClassifyTransferRule(item.ProjectedValue())
}
