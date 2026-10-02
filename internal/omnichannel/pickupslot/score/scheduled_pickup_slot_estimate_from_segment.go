package score

import (
	pickupslotbudget "github.com/hounddogai/protomap-test-golang/internal/omnichannel/pickupslot/budget"
)

func SummarizePrimaryPickupSlotSegmentsForEstimate(items []*pickupslotbudget.PrimaryPickupSlotSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveScheduledPickupSlotEstimatesFromSegment(items []*pickupslotbudget.PrimaryPickupSlotSegment) []*ScheduledPickupSlotEstimate {
	out := []*ScheduledPickupSlotEstimate{}
	for _, item := range items {
		derived := NewScheduledPickupSlotEstimate(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func EstimateScheduledPickupSlotEstimate(item *ScheduledPickupSlotEstimate) string {
	return pickupslotbudget.NormalizePrimaryPickupSlotSegmentCode(item.Code)
}
