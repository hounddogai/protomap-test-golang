package overrideitem

import (
	handoffsummary "github.com/hounddogai/protomap-test-golang/internal/omnichannel/handoff/summary"
)

func SummarizeHandoffSummariesForAssignment(items []*handoffsummary.HandoffSummary) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveHandoffAssignmentsFromSummary(items []*handoffsummary.HandoffSummary) []*HandoffAssignment {
	out := []*HandoffAssignment{}
	for _, item := range items {
		derived := NewHandoffAssignment(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ComputeHandoffAssignment(item *HandoffAssignment) string {
	return handoffsummary.HandoffSummaryBucket(item.AdjustedVolume())
}
