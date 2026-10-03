package threshold

import (
	pickupslotproposal "github.com/hounddogai/protomap-test-golang/internal/omnichannel/pickupslot/proposal"
)

func SummarizePickupSlotAllocationsForThreshold(items []*pickupslotproposal.PickupSlotAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DerivePickupSlotThresholdsFromAllocation(items []*pickupslotproposal.PickupSlotAllocation) []*PickupSlotThreshold {
	out := []*PickupSlotThreshold{}
	for _, item := range items {
		derived := NewPickupSlotThreshold(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScorePickupSlotThreshold(item *PickupSlotThreshold) string {
	return pickupslotproposal.NormalizePickupSlotDraftCode(item.Code)
}
