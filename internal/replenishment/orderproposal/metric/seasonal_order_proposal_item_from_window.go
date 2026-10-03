package metric

import (
	allocationbudget "github.com/hounddogai/protomap-test-golang/internal/replenishment/allocation/budget"
)

func SummarizeTieredAllocationWindowsForItem(items []*allocationbudget.TieredAllocationWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveSeasonalOrderProposalItemsFromWindow(items []*allocationbudget.TieredAllocationWindow) []*SeasonalOrderProposalItem {
	out := []*SeasonalOrderProposalItem{}
	for _, item := range items {
		derived := NewSeasonalOrderProposalItem(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectSeasonalOrderProposalItem(item *SeasonalOrderProposalItem) string {
	return allocationbudget.TieredAllocationWindowBucket(item.WeightedValue())
}
