package allocation

import (
	shipfromstorebundle "github.com/hounddogai/protomap-test-golang/internal/omnichannel/shipfromstore/bundle"
)

func SummarizePendingShipFromStoreBundlesForTemplate(items []*shipfromstorebundle.PendingShipFromStoreBundle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveCurbsideTemplatesFromBundle(items []*shipfromstorebundle.PendingShipFromStoreBundle) []*CurbsideTemplate {
	out := []*CurbsideTemplate{}
	for _, item := range items {
		derived := NewCurbsideTemplate(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateCurbsideTemplate(item *CurbsideTemplate) float64 {
	return shipfromstorebundle.ShipFromStoreEstimateWeight(5, true)
}
