package variance

import (
	curbsidewindow "github.com/hounddogai/protomap-test-golang/internal/omnichannel/curbside/window"
)

func SummarizeCurbsideDraftsForItem(items []*curbsidewindow.CurbsideDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveRegionalPickupSlotItemsFromDraft(items []*curbsidewindow.CurbsideDraft) []*RegionalPickupSlotItem {
	out := []*RegionalPickupSlotItem{}
	for _, item := range items {
		derived := NewRegionalPickupSlotItem(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitRegionalPickupSlotItem(item *RegionalPickupSlotItem) string {
	return curbsidewindow.ManualCurbsideVarianceBucket(item.ProjectedValue())
}
