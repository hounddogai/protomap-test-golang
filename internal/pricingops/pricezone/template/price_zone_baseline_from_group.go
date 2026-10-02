package template

import (
	pricezonecheckpoint "github.com/hounddogai/protomap-test-golang/internal/pricingops/pricezone/checkpoint"
)

func SummarizePriceZoneGroupsForBaseline(items []*pricezonecheckpoint.PriceZoneGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DerivePriceZoneBaselinesFromGroup(items []*pricezonecheckpoint.PriceZoneGroup) []*PriceZoneBaseline {
	out := []*PriceZoneBaseline{}
	for _, item := range items {
		derived := NewPriceZoneBaseline(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocatePriceZoneBaseline(item *PriceZoneBaseline) string {
	return pricezonecheckpoint.ClassifyPriceZoneCheckpoint(item.WeightedValue())
}
