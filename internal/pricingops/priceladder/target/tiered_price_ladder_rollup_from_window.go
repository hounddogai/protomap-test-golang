package target

import (
	promoplantier "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/tier"
)

func SummarizePendingPromoPlanWindowsForRollup(items []*promoplantier.PendingPromoPlanWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveTieredPriceLadderRollupsFromWindow(items []*promoplantier.PendingPromoPlanWindow) []*TieredPriceLadderRollup {
	out := []*TieredPriceLadderRollup{}
	for _, item := range items {
		derived := NewTieredPriceLadderRollup(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveTieredPriceLadderRollup(item *TieredPriceLadderRollup) string {
	return promoplantier.PendingPromoPlanWindowBucket(item.MeasuredValue())
}
