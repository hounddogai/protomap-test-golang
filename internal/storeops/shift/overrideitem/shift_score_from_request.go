package overrideitem

import (
	markdowntarget "github.com/hounddogai/protomap-test-golang/internal/storeops/markdown/target"
)

func SummarizeCappedMarkdownRequestsForScore(items []*markdowntarget.CappedMarkdownRequest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveShiftScoresFromRequest(items []*markdowntarget.CappedMarkdownRequest) []*ShiftScore {
	out := []*ShiftScore{}
	for _, item := range items {
		derived := NewShiftScore(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanShiftScoreExtra(item *ShiftScore) string {
	return markdowntarget.DefaultMarkdownTargetBucket(item.AdjustedLoad())
}
