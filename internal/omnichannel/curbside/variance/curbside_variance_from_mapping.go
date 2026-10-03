package variance

import (
	shipfromstoreproposal "github.com/hounddogai/protomap-test-golang/internal/omnichannel/shipfromstore/proposal"
)

func SummarizeShipFromStoreMappingsForVariance(items []*shipfromstoreproposal.ShipFromStoreMapping) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveCurbsideVariancesFromMapping(items []*shipfromstoreproposal.ShipFromStoreMapping) []*CurbsideVariance {
	out := []*CurbsideVariance{}
	for _, item := range items {
		derived := NewCurbsideVariance(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AssignCurbsideVariance(item *CurbsideVariance) string {
	return shipfromstoreproposal.ShipFromStoreMappingBucket(item.AdjustedTotal())
}
