package storedraft

import (
	pickupslotvariance "github.com/hounddogai/protomap-test-golang/internal/omnichannel/pickupslot/variance"
)

func SummarizeFallbackPickupSlotVariancesForTemplate(items []*pickupslotvariance.FallbackPickupSlotVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveManualShipFromStoreTemplatesFromVariance(items []*pickupslotvariance.FallbackPickupSlotVariance) []*ManualShipFromStoreTemplate {
	out := []*ManualShipFromStoreTemplate{}
	for _, item := range items {
		derived := NewManualShipFromStoreTemplate(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceManualShipFromStoreTemplate(item *ManualShipFromStoreTemplate) string {
	return pickupslotvariance.ClassifyFallbackPickupSlotVariance(item.MeasuredValue())
}
