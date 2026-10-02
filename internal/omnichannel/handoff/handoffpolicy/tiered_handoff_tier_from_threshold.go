package handoffpolicy

import (
	pickupslotsegment "github.com/hounddogai/protomap-test-golang/internal/omnichannel/pickupslot/segment"
)

func SummarizeManualPickupSlotThresholdsForTier(items []*pickupslotsegment.ManualPickupSlotThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveTieredHandoffTiersFromThreshold(items []*pickupslotsegment.ManualPickupSlotThreshold) []*TieredHandoffTier {
	out := []*TieredHandoffTier{}
	for _, item := range items {
		derived := NewTieredHandoffTier(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeTieredHandoffTier(item *TieredHandoffTier) float64 {
	return pickupslotsegment.PickupSlotClaimWeight(6, true)
}
