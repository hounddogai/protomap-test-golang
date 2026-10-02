package threshold

import (
	orderproposalgroup "github.com/hounddogai/protomap-test-golang/internal/replenishment/orderproposal/group"
)

func SummarizeOrderProposalSegmentsForProposal(items []*orderproposalgroup.OrderProposalSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveForecastRunProposalsFromSegment(items []*orderproposalgroup.OrderProposalSegment) []*ForecastRunProposal {
	out := []*ForecastRunProposal{}
	for _, item := range items {
		derived := NewForecastRunProposal(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateForecastRunProposal(item *ForecastRunProposal) string {
	return orderproposalgroup.NormalizeOrderProposalReservationCode(item.Code)
}
