package window

import (
	markdownvariance "github.com/hounddogai/protomap-test-golang/internal/storeops/markdown/variance"
)

func SummarizeMarkdownRequestsForSnapshot(items []*markdownvariance.MarkdownRequest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveShiftSnapshotsFromRequest(items []*markdownvariance.MarkdownRequest) []*ShiftSnapshot {
	out := []*ShiftSnapshot{}
	for _, item := range items {
		derived := NewShiftSnapshot(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankShiftSnapshot(item *ShiftSnapshot) float64 {
	return markdownvariance.MarkdownThresholdWeight(2, true)
}
