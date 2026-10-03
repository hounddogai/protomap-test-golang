package bundle

import (
	clickreserveadjustment "github.com/hounddogai/protomap-test-golang/internal/omnichannel/clickreserve/adjustment"
)

func SummarizeStrictClickReserveEstimatesForBundle(items []*clickreserveadjustment.StrictClickReserveEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveTieredShipFromStoreBundlesFromEstimate(items []*clickreserveadjustment.StrictClickReserveEstimate) []*TieredShipFromStoreBundle {
	out := []*TieredShipFromStoreBundle{}
	for _, item := range items {
		derived := NewTieredShipFromStoreBundle(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyTieredShipFromStoreBundleExtra(item *TieredShipFromStoreBundle) string {
	return clickreserveadjustment.ClickReserveAdjustmentBucket(item.ProjectedValue())
}
