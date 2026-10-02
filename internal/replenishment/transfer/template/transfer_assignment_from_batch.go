package template

import (
	orderproposalproposalgroup "github.com/hounddogai/protomap-test-golang/internal/replenishment/orderproposal/proposalgroup"
)

func SummarizeRegionalOrderProposalBatchesForAssignment(items []*orderproposalproposalgroup.RegionalOrderProposalBatch) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveTransferAssignmentsFromBatch(items []*orderproposalproposalgroup.RegionalOrderProposalBatch) []*TransferAssignment {
	out := []*TransferAssignment{}
	for _, item := range items {
		derived := NewTransferAssignment(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SummarizeTransferAssignment(item *TransferAssignment) float64 {
	return orderproposalproposalgroup.DefaultOrderProposalNoticeWeight(7, true)
}
