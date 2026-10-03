package request

import (
	priceladdertarget "github.com/hounddogai/protomap-test-golang/internal/pricingops/priceladder/target"
)

func SummarizePriceLadderProfilesForScore(items []*priceladdertarget.PriceLadderProfile) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveClearanceScoresFromProfile(items []*priceladdertarget.PriceLadderProfile) []*ClearanceScore {
	out := []*ClearanceScore{}
	for _, item := range items {
		derived := NewClearanceScore(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeClearanceScore(item *ClearanceScore) string {
	return priceladdertarget.NormalizePriceLadderProfileCode(item.Code)
}
