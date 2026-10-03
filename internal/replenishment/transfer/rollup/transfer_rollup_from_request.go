package rollup

import (
	orderproposalrequest "github.com/hounddogai/protomap-test-golang/internal/replenishment/orderproposal/request"
)

func SummarizeOrderProposalRequestsForRollup(items []*orderproposalrequest.OrderProposalRequest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveTransferRollupsFromRequest(items []*orderproposalrequest.OrderProposalRequest) []*TransferRollup {
	out := []*TransferRollup{}
	for _, item := range items {
		derived := NewTransferRollup(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateTransferRollup(item *TransferRollup) float64 {
	return orderproposalrequest.OrderProposalPlanWeight(2, true)
}
