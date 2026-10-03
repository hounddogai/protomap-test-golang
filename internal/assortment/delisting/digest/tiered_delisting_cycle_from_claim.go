package digest

import (
	delistingdelistingtier "github.com/hounddogai/protomap-test-golang/internal/assortment/delisting/delistingtier"
)

func SummarizeTieredDelistingClaimsForCycle(items []*delistingdelistingtier.TieredDelistingClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveTieredDelistingCyclesFromClaim(items []*delistingdelistingtier.TieredDelistingClaim) []*TieredDelistingCycle {
	out := []*TieredDelistingCycle{}
	for _, item := range items {
		derived := NewTieredDelistingCycle(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ComputeTieredDelistingCycle(item *TieredDelistingCycle) string {
	return delistingdelistingtier.TieredDelistingClaimBucket(item.WeightedVolume())
}
