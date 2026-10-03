package review

import (
	orderproposalmapping "github.com/hounddogai/protomap-test-golang/internal/replenishment/orderproposal/mapping"
)

func SummarizeDefaultOrderProposalEstimatesForOverride(items []*orderproposalmapping.DefaultOrderProposalEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveTransferOverridesFromEstimate(items []*orderproposalmapping.DefaultOrderProposalEstimate) []*TransferOverride {
	out := []*TransferOverride{}
	for _, item := range items {
		derived := NewTransferOverride(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateTransferOverride(item *TransferOverride) string {
	return orderproposalmapping.NormalizeOrderProposalSnapshotCode(item.Code)
}
