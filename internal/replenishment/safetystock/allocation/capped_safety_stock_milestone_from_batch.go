package allocation

import (
	orderproposalproposalgroup "github.com/hounddogai/protomap-test-golang/internal/replenishment/orderproposal/proposalgroup"
)

func SummarizeRegionalOrderProposalBatchesForMilestone(items []*orderproposalproposalgroup.RegionalOrderProposalBatch) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveCappedSafetyStockMilestonesFromBatch(items []*orderproposalproposalgroup.RegionalOrderProposalBatch) []*CappedSafetyStockMilestone {
	out := []*CappedSafetyStockMilestone{}
	for _, item := range items {
		derived := NewCappedSafetyStockMilestone(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ProjectCappedSafetyStockMilestone(item *CappedSafetyStockMilestone) float64 {
	return orderproposalproposalgroup.DefaultOrderProposalNoticeWeight(6, true)
}
