package summary

import (
	endlessaislegroup "github.com/hounddogai/protomap-test-golang/internal/omnichannel/endlessaisle/group"
)

func SummarizeEndlessAisleThresholdsForReservation(items []*endlessaislegroup.EndlessAisleThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DerivePickupSlotReservationsFromThreshold(items []*endlessaislegroup.EndlessAisleThreshold) []*PickupSlotReservation {
	out := []*PickupSlotReservation{}
	for _, item := range items {
		derived := NewPickupSlotReservation(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizePickupSlotReservation(item *PickupSlotReservation) float64 {
	return endlessaislegroup.EndlessAislePreferenceWeight(7, true)
}
