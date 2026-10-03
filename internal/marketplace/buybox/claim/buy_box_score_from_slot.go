package claim

import (
	payoutholdholdplan "github.com/hounddogai/protomap-test-golang/internal/marketplace/payouthold/holdplan"
)

func SummarizeBatchedPayoutHoldSlotsForScore(items []*payoutholdholdplan.BatchedPayoutHoldSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveBuyBoxScoresFromSlot(items []*payoutholdholdplan.BatchedPayoutHoldSlot) []*BuyBoxScore {
	out := []*BuyBoxScore{}
	for _, item := range items {
		derived := NewBuyBoxScore(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateBuyBoxScore(item *BuyBoxScore) string {
	return payoutholdholdplan.NormalizeBatchedPayoutHoldSlotCode(item.Code)
}
