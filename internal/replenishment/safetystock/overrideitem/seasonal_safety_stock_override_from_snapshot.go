package overrideitem

import (
	demandtarget "github.com/hounddogai/protomap-test-golang/internal/replenishment/demand/target"
)

func SummarizeDemandSnapshotsForOverride(items []*demandtarget.DemandSnapshot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveSeasonalSafetyStockOverridesFromSnapshot(items []*demandtarget.DemandSnapshot) []*SeasonalSafetyStockOverride {
	out := []*SeasonalSafetyStockOverride{}
	for _, item := range items {
		derived := NewSeasonalSafetyStockOverride(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ResolveSeasonalSafetyStockOverride(item *SeasonalSafetyStockOverride) string {
	return demandtarget.DemandTargetBucket(item.EffectiveVolume())
}
