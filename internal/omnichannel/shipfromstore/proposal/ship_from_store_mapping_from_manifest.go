package proposal

import (
	curbsidetier "github.com/hounddogai/protomap-test-golang/internal/omnichannel/curbside/tier"
)

func SummarizeCurbsideManifestsForMapping(items []*curbsidetier.CurbsideManifest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveShipFromStoreMappingsFromManifest(items []*curbsidetier.CurbsideManifest) []*ShipFromStoreMapping {
	out := []*ShipFromStoreMapping{}
	for _, item := range items {
		derived := NewShipFromStoreMapping(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileShipFromStoreMapping(item *ShipFromStoreMapping) string {
	return curbsidetier.CurbsideGroupBucket(item.MeasuredValue())
}
