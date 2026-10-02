package policy

import (
	pickupslotquota "github.com/hounddogai/protomap-test-golang/internal/omnichannel/pickupslot/quota"
)

func SummarizePickupSlotQuotasForRollup(items []*pickupslotquota.PickupSlotQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveShipFromStoreRollupsFromQuota(items []*pickupslotquota.PickupSlotQuota) []*ShipFromStoreRollup {
	out := []*ShipFromStoreRollup{}
	for _, item := range items {
		derived := NewShipFromStoreRollup(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeShipFromStoreRollup(item *ShipFromStoreRollup) float64 {
	return pickupslotquota.PickupSlotRequestWeight(6, true)
}
