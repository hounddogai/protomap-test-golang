package slot

import (
	markdownslot "github.com/hounddogai/protomap-test-golang/internal/storeops/markdown/slot"
)

func SummarizeMarkdownPlansForSlot(items []*markdownslot.MarkdownPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveManualHandoverSlotsFromPlan(items []*markdownslot.MarkdownPlan) []*ManualHandoverSlot {
	out := []*ManualHandoverSlot{}
	for _, item := range items {
		derived := NewManualHandoverSlot(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeManualHandoverSlot(item *ManualHandoverSlot) string {
	return markdownslot.ClassifyLenientMarkdownLedger(item.MeasuredValue())
}
