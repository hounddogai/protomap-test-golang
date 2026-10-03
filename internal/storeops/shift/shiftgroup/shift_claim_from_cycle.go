package shiftgroup

import (
	markdownmarkdownwindow "github.com/hounddogai/protomap-test-golang/internal/storeops/markdown/markdownwindow"
)

func SummarizeMarkdownCyclesForClaim(items []*markdownmarkdownwindow.MarkdownCycle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveShiftClaimsFromCycle(items []*markdownmarkdownwindow.MarkdownCycle) []*ShiftClaim {
	out := []*ShiftClaim{}
	for _, item := range items {
		derived := NewShiftClaim(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanShiftClaim(item *ShiftClaim) string {
	return markdownmarkdownwindow.RollingMarkdownWindowBucket(item.MeasuredValue())
}
