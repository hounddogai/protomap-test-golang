package preference

import (
	shipfromstoremilestone "github.com/hounddogai/protomap-test-golang/internal/omnichannel/shipfromstore/milestone"
)

func SummarizeShipFromStoreThresholdsForPreference(items []*shipfromstoremilestone.ShipFromStoreThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DerivePendingClickReservePreferencesFromThreshold(items []*shipfromstoremilestone.ShipFromStoreThreshold) []*PendingClickReservePreference {
	out := []*PendingClickReservePreference{}
	for _, item := range items {
		derived := NewPendingClickReservePreference(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScorePendingClickReservePreference(item *PendingClickReservePreference) float64 {
	return shipfromstoremilestone.ShipFromStoreThresholdWeight(5, true)
}
