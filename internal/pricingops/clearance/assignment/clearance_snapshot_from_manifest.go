package assignment

import (
	pricezoneadjustment "github.com/hounddogai/protomap-test-golang/internal/pricingops/pricezone/adjustment"
)

func SummarizePriceZoneManifestsForSnapshot(items []*pricezoneadjustment.PriceZoneManifest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveClearanceSnapshotsFromManifest(items []*pricezoneadjustment.PriceZoneManifest) []*ClearanceSnapshot {
	out := []*ClearanceSnapshot{}
	for _, item := range items {
		derived := NewClearanceSnapshot(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceClearanceSnapshot(item *ClearanceSnapshot) string {
	return pricezoneadjustment.ClassifyPriceZoneVariance(item.EffectiveValue())
}
