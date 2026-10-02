package markdownwindow

import (
	shiftgroup "github.com/hounddogai/protomap-test-golang/internal/storeops/shift/group"
)

func SummarizeGlobalShiftQuotasForTemplate(items []*shiftgroup.GlobalShiftQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveMarkdownTemplatesFromQuota(items []*shiftgroup.GlobalShiftQuota) []*MarkdownTemplate {
	out := []*MarkdownTemplate{}
	for _, item := range items {
		derived := NewMarkdownTemplate(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyMarkdownTemplate(item *MarkdownTemplate) float64 {
	return shiftgroup.ShiftAssignmentWeight(1, true)
}
