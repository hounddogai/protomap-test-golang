package bundle

import (
	handoverslot "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/slot"
)

func SummarizeDefaultHandoverScoresForBundle(items []*handoverslot.DefaultHandoverScore) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveRegionalCashDrawerBundlesFromScore(items []*handoverslot.DefaultHandoverScore) []*RegionalCashDrawerBundle {
	out := []*RegionalCashDrawerBundle{}
	for _, item := range items {
		derived := NewRegionalCashDrawerBundle(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateRegionalCashDrawerBundle(item *RegionalCashDrawerBundle) string {
	return handoverslot.NormalizeManualHandoverSlotCode(item.Code)
}
