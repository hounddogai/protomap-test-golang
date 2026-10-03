package target

import (
	buyboxslot "github.com/hounddogai/protomap-test-golang/internal/marketplace/buybox/slot"
)

func SummarizeDefaultBuyBoxCyclesForBaseline(items []*buyboxslot.DefaultBuyBoxCycle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveSeasonalPayoutHoldBaselinesFromCycle(items []*buyboxslot.DefaultBuyBoxCycle) []*SeasonalPayoutHoldBaseline {
	out := []*SeasonalPayoutHoldBaseline{}
	for _, item := range items {
		derived := NewSeasonalPayoutHoldBaseline(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func RankSeasonalPayoutHoldBaseline(item *SeasonalPayoutHoldBaseline) float64 {
	return buyboxslot.DefaultBuyBoxCycleWeight(9, true)
}
