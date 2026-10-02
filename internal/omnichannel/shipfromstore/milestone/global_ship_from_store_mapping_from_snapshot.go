package milestone

import (
	clickreservesnapshot "github.com/hounddogai/protomap-test-golang/internal/omnichannel/clickreserve/snapshot"
)

func SummarizeLenientClickReserveSnapshotsForMapping(items []*clickreservesnapshot.LenientClickReserveSnapshot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveGlobalShipFromStoreMappingsFromSnapshot(items []*clickreservesnapshot.LenientClickReserveSnapshot) []*GlobalShipFromStoreMapping {
	out := []*GlobalShipFromStoreMapping{}
	for _, item := range items {
		derived := NewGlobalShipFromStoreMapping(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ComputeGlobalShipFromStoreMapping(item *GlobalShipFromStoreMapping) string {
	return clickreservesnapshot.ClickReserveVarianceBucket(item.AdjustedTotal())
}
