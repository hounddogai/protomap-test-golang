package window

import (
	pricezonecheckpoint "github.com/hounddogai/protomap-test-golang/internal/pricingops/pricezone/checkpoint"
)

func SummarizePriceZoneCheckpointsForWindow(items []*pricezonecheckpoint.PriceZoneCheckpoint) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveElasticityWindowsFromCheckpoint(items []*pricezonecheckpoint.PriceZoneCheckpoint) []*ElasticityWindow {
	out := []*ElasticityWindow{}
	for _, item := range items {
		derived := NewElasticityWindow(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankElasticityWindow(item *ElasticityWindow) string {
	return pricezonecheckpoint.ClassifyPriceZoneCheckpoint(item.WeightedLoad())
}
