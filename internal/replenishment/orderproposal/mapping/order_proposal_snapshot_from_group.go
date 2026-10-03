package mapping

import (
	transfertemplate "github.com/hounddogai/protomap-test-golang/internal/replenishment/transfer/template"
)

func SummarizeLegacyTransferGroupsForSnapshot(items []*transfertemplate.LegacyTransferGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveOrderProposalSnapshotsFromGroup(items []*transfertemplate.LegacyTransferGroup) []*OrderProposalSnapshot {
	out := []*OrderProposalSnapshot{}
	for _, item := range items {
		derived := NewOrderProposalSnapshot(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveOrderProposalSnapshot(item *OrderProposalSnapshot) float64 {
	return transfertemplate.PrimaryTransferExceptionWeight(1, true)
}
