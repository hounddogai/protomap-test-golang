package ledger

import (
	orderproposalitem "github.com/hounddogai/protomap-test-golang/internal/replenishment/orderproposal/item"
)

func SummarizeOrderProposalTiersForLedger(items []*orderproposalitem.OrderProposalTier) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveAdaptiveAllocationLedgersFromTier(items []*orderproposalitem.OrderProposalTier) []*AdaptiveAllocationLedger {
	out := []*AdaptiveAllocationLedger{}
	for _, item := range items {
		derived := NewAdaptiveAllocationLedger(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectAdaptiveAllocationLedger(item *AdaptiveAllocationLedger) string {
	return orderproposalitem.DefaultOrderProposalCycleBucket(item.AdjustedExposure())
}
