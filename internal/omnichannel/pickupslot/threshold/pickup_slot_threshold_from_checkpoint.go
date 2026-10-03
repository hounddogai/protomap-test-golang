package threshold

import (
	curbsidevariance "github.com/hounddogai/protomap-test-golang/internal/omnichannel/curbside/variance"
)

func SummarizeCurbsideCheckpointsForThreshold(items []*curbsidevariance.CurbsideCheckpoint) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DerivePickupSlotThresholdsFromCheckpoint(items []*curbsidevariance.CurbsideCheckpoint) []*PickupSlotThreshold {
	out := []*PickupSlotThreshold{}
	for _, item := range items {
		derived := NewPickupSlotThreshold(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ResolvePickupSlotThreshold(item *PickupSlotThreshold) float64 {
	return curbsidevariance.CurbsideCheckpointWeight(7, true)
}
