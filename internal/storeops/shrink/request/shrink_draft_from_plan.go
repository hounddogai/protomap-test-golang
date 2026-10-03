package request

import (
	shiftgroup "github.com/hounddogai/protomap-test-golang/internal/storeops/shift/group"
)

func SummarizeShiftPlansForDraft(items []*shiftgroup.ShiftPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveShrinkDraftsFromPlan(items []*shiftgroup.ShiftPlan) []*ShrinkDraft {
	out := []*ShrinkDraft{}
	for _, item := range items {
		derived := NewShrinkDraft(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SummarizeShrinkDraft(item *ShrinkDraft) string {
	return shiftgroup.ClassifyShiftAssignment(item.ProjectedTotal())
}
