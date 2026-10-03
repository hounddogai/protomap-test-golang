package target

import (
	priceladderassignment "github.com/hounddogai/protomap-test-golang/internal/pricingops/priceladder/assignment"
)

func SummarizePriceLadderAssignmentsForRollup(items []*priceladderassignment.PriceLadderAssignment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveTieredPriceLadderRollupsFromAssignment(items []*priceladderassignment.PriceLadderAssignment) []*TieredPriceLadderRollup {
	out := []*TieredPriceLadderRollup{}
	for _, item := range items {
		derived := NewTieredPriceLadderRollup(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeTieredPriceLadderRollup(item *TieredPriceLadderRollup) string {
	return priceladderassignment.NormalizePriceLadderAssignmentCode(item.Code)
}
