package proposal

import (
	pickupslotforecast "github.com/hounddogai/protomap-test-golang/internal/omnichannel/pickupslot/forecast"
)

func SummarizePickupSlotMetricsForDraft(items []*pickupslotforecast.PickupSlotMetric) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DerivePickupSlotDraftsFromMetric(items []*pickupslotforecast.PickupSlotMetric) []*PickupSlotDraft {
	out := []*PickupSlotDraft{}
	for _, item := range items {
		derived := NewPickupSlotDraft(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettlePickupSlotDraft(item *PickupSlotDraft) string {
	return pickupslotforecast.PickupSlotMetricBucket(item.WeightedValue())
}
