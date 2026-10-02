package planprofile

import (
	pricezonezonecheckpoint "github.com/hounddogai/protomap-test-golang/internal/pricingops/pricezone/zonecheckpoint"
)

func SummarizeManualPriceZoneCheckpointsForProfile(items []*pricezonezonecheckpoint.ManualPriceZoneCheckpoint) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveFallbackPromoPlanProfilesFromCheckpoint(items []*pricezonezonecheckpoint.ManualPriceZoneCheckpoint) []*FallbackPromoPlanProfile {
	out := []*FallbackPromoPlanProfile{}
	for _, item := range items {
		derived := NewFallbackPromoPlanProfile(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func RankFallbackPromoPlanProfile(item *FallbackPromoPlanProfile) string {
	return pricezonezonecheckpoint.NormalizeManualPriceZoneCheckpointCode(item.Code)
}
