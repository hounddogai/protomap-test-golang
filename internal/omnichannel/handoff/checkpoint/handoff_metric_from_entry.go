package checkpoint

import (
	pickupslotproposal "github.com/hounddogai/protomap-test-golang/internal/omnichannel/pickupslot/proposal"
)

func SummarizePickupSlotEntriesForMetric(items []*pickupslotproposal.PickupSlotEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveHandoffMetricsFromEntry(items []*pickupslotproposal.PickupSlotEntry) []*HandoffMetric {
	out := []*HandoffMetric{}
	for _, item := range items {
		derived := NewHandoffMetric(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanHandoffMetric(item *HandoffMetric) string {
	return pickupslotproposal.ClassifyPickupSlotProposal(item.WeightedTotal())
}
