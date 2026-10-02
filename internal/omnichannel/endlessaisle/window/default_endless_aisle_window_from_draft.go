package window

import (
	shipfromstoredraft "github.com/hounddogai/protomap-test-golang/internal/omnichannel/shipfromstore/draft"
)

func SummarizeShipFromStoreDraftsForWindow(items []*shipfromstoredraft.ShipFromStoreDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveDefaultEndlessAisleWindowsFromDraft(items []*shipfromstoredraft.ShipFromStoreDraft) []*DefaultEndlessAisleWindow {
	out := []*DefaultEndlessAisleWindow{}
	for _, item := range items {
		derived := NewDefaultEndlessAisleWindow(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanDefaultEndlessAisleWindow(item *DefaultEndlessAisleWindow) string {
	return shipfromstoredraft.NormalizeScheduledShipFromStoreAuditCode(item.Code)
}
