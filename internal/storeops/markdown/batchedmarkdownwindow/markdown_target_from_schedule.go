package batchedmarkdownwindow

import (
	handoverschedule "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/schedule"
)

func SummarizeHandoverSchedulesForTarget(items []*handoverschedule.HandoverSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveMarkdownTargetsFromSchedule(items []*handoverschedule.HandoverSchedule) []*MarkdownTarget {
	out := []*MarkdownTarget{}
	for _, item := range items {
		derived := NewMarkdownTarget(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchMarkdownTarget(item *MarkdownTarget) float64 {
	return handoverschedule.HandoverBatchWeight(8, true)
}
