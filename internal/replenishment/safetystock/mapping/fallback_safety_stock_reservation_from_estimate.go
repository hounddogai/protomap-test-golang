package mapping

import (
	orderproposalproposalbatch "github.com/hounddogai/protomap-test-golang/internal/replenishment/orderproposal/proposalbatch"
)

func SummarizeOrderProposalEstimatesForReservation(items []*orderproposalproposalbatch.OrderProposalEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveFallbackSafetyStockReservationsFromEstimate(items []*orderproposalproposalbatch.OrderProposalEstimate) []*FallbackSafetyStockReservation {
	out := []*FallbackSafetyStockReservation{}
	for _, item := range items {
		derived := NewFallbackSafetyStockReservation(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyFallbackSafetyStockReservation(item *FallbackSafetyStockReservation) string {
	return orderproposalproposalbatch.OrderProposalOverrideBucket(item.MeasuredValue())
}
