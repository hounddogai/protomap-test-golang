package profile

import (
	handoverslot "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/slot"
)

func SummarizeManualHandoverSlotsForVariance(items []*handoverslot.ManualHandoverSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveGlobalMarkdownVariancesFromSlot(items []*handoverslot.ManualHandoverSlot) []*GlobalMarkdownVariance {
	out := []*GlobalMarkdownVariance{}
	for _, item := range items {
		derived := NewGlobalMarkdownVariance(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ApplyGlobalMarkdownVariance(item *GlobalMarkdownVariance) string {
	return handoverslot.NormalizeManualHandoverSlotCode(item.Code)
}
