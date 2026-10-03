package notice

import (
	safetystockoverrideitem "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/overrideitem"
)

func SummarizeLegacySafetyStockGroupsForNotice(items []*safetystockoverrideitem.LegacySafetyStockGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveTransferNoticesFromGroup(items []*safetystockoverrideitem.LegacySafetyStockGroup) []*TransferNotice {
	out := []*TransferNotice{}
	for _, item := range items {
		derived := NewTransferNotice(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignTransferNotice(item *TransferNotice) float64 {
	return safetystockoverrideitem.SeasonalSafetyStockOverrideWeight(6, true)
}
