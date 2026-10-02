package segment

import (
	stylistwindow "github.com/hounddogai/protomap-test-golang/internal/clienteling/stylist/window"
)

func SummarizeStylistWindowsForTemplate(items []*stylistwindow.StylistWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveLookbookTemplatesFromWindow(items []*stylistwindow.StylistWindow) []*LookbookTemplate {
	out := []*LookbookTemplate{}
	for _, item := range items {
		derived := NewLookbookTemplate(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AllocateLookbookTemplate(item *LookbookTemplate) float64 {
	return stylistwindow.StylistMilestoneWeight(5, true)
}
