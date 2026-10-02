package tier

import (
	orderproposalbatch "github.com/hounddogai/protomap-test-golang/internal/replenishment/orderproposal/batch"
)

func SummarizeOrderProposalAdjustmentsForTier(items []*orderproposalbatch.OrderProposalAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveTransferTiersFromAdjustment(items []*orderproposalbatch.OrderProposalAdjustment) []*TransferTier {
	out := []*TransferTier{}
	for _, item := range items {
		derived := NewTransferTier(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateTransferTier(item *TransferTier) string {
	return orderproposalbatch.OrderProposalAdjustmentBucket(item.MeasuredValue())
}
