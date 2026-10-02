package digest

import (
	shipfromstorestoredraft "github.com/hounddogai/protomap-test-golang/internal/omnichannel/shipfromstore/storedraft"
)

func SummarizeShipFromStoreAgreementsForWindow(items []*shipfromstorestoredraft.ShipFromStoreAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveGlobalPickupSlotWindowsFromAgreement(items []*shipfromstorestoredraft.ShipFromStoreAgreement) []*GlobalPickupSlotWindow {
	out := []*GlobalPickupSlotWindow{}
	for _, item := range items {
		derived := NewGlobalPickupSlotWindow(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanGlobalPickupSlotWindow(item *GlobalPickupSlotWindow) string {
	return shipfromstorestoredraft.ClassifyManualShipFromStoreTemplate(item.MeasuredValue())
}
