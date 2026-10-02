package milestone

import (
	markdownslot "github.com/hounddogai/protomap-test-golang/internal/storeops/markdown/slot"
)

func SummarizeMarkdownAllocationsForAssignment(items []*markdownslot.MarkdownAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DerivePrimaryTaskAssignmentsFromAllocation(items []*markdownslot.MarkdownAllocation) []*PrimaryTaskAssignment {
	out := []*PrimaryTaskAssignment{}
	for _, item := range items {
		derived := NewPrimaryTaskAssignment(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimatePrimaryTaskAssignment(item *PrimaryTaskAssignment) string {
	return markdownslot.ClassifyLenientMarkdownLedger(item.WeightedTotal())
}
