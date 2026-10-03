package shiftschedule

import (
	markdownbatchedmarkdownwindow "github.com/hounddogai/protomap-test-golang/internal/storeops/markdown/batchedmarkdownwindow"
)

func SummarizeMarkdownTargetsForSchedule(items []*markdownbatchedmarkdownwindow.MarkdownTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveManualShiftSchedulesFromTarget(items []*markdownbatchedmarkdownwindow.MarkdownTarget) []*ManualShiftSchedule {
	out := []*ManualShiftSchedule{}
	for _, item := range items {
		derived := NewManualShiftSchedule(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitManualShiftSchedule(item *ManualShiftSchedule) float64 {
	return markdownbatchedmarkdownwindow.MarkdownOverrideWeight(2, true)
}
