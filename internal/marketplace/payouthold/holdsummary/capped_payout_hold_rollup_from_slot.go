package holdsummary

import (
	buyboxboxslot "github.com/hounddogai/protomap-test-golang/internal/marketplace/buybox/boxslot"
)

func SummarizeCappedBuyBoxSlotsForRollup(items []*buyboxboxslot.CappedBuyBoxSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveCappedPayoutHoldRollupsFromSlot(items []*buyboxboxslot.CappedBuyBoxSlot) []*CappedPayoutHoldRollup {
	out := []*CappedPayoutHoldRollup{}
	for _, item := range items {
		derived := NewCappedPayoutHoldRollup(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateCappedPayoutHoldRollup(item *CappedPayoutHoldRollup) string {
	return buyboxboxslot.BuyBoxRecordBucket(item.WeightedVolume())
}
