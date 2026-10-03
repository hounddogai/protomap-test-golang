package adjustment

import (
	buyboxboxslot "github.com/hounddogai/protomap-test-golang/internal/marketplace/buybox/boxslot"
)

func SummarizeCappedBuyBoxSlotsForEntry(items []*buyboxboxslot.CappedBuyBoxSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveCommissionEntriesFromSlot(items []*buyboxboxslot.CappedBuyBoxSlot) []*CommissionEntry {
	out := []*CommissionEntry{}
	for _, item := range items {
		derived := NewCommissionEntry(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateCommissionEntry(item *CommissionEntry) string {
	return buyboxboxslot.NormalizeCappedBuyBoxSlotCode(item.Code)
}
