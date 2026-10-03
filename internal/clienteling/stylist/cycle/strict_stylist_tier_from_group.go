package cycle

import (
	stylistoverrideitem "github.com/hounddogai/protomap-test-golang/internal/clienteling/stylist/overrideitem"
)

func SummarizeStylistGroupsForTier(items []*stylistoverrideitem.StylistGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveStrictStylistTiersFromGroup(items []*stylistoverrideitem.StylistGroup) []*StrictStylistTier {
	out := []*StrictStylistTier{}
	for _, item := range items {
		derived := NewStrictStylistTier(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleStrictStylistTier(item *StrictStylistTier) string {
	return stylistoverrideitem.ClassifyStylistGroup(item.ProjectedExposure())
}
