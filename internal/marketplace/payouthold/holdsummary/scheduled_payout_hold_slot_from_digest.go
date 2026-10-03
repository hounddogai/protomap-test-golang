package holdsummary

import (
	payoutholdledger "github.com/hounddogai/protomap-test-golang/internal/marketplace/payouthold/ledger"
)

func SummarizePayoutHoldDigestsForSlot(items []*payoutholdledger.PayoutHoldDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveScheduledPayoutHoldSlotsFromDigest(items []*payoutholdledger.PayoutHoldDigest) []*ScheduledPayoutHoldSlot {
	out := []*ScheduledPayoutHoldSlot{}
	for _, item := range items {
		derived := NewScheduledPayoutHoldSlot(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreScheduledPayoutHoldSlot(item *ScheduledPayoutHoldSlot) string {
	return payoutholdledger.ClassifyPayoutHoldDigest(item.WeightedVolume())
}
