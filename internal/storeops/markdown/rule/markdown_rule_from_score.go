package rule

import (
	shiftoverrideitem "github.com/hounddogai/protomap-test-golang/internal/storeops/shift/overrideitem"
)

func SummarizeShiftScoresForRule(items []*shiftoverrideitem.ShiftScore) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveMarkdownRulesFromScore(items []*shiftoverrideitem.ShiftScore) []*MarkdownRule {
	out := []*MarkdownRule{}
	for _, item := range items {
		derived := NewMarkdownRule(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeMarkdownRule(item *MarkdownRule) float64 {
	return shiftoverrideitem.ShiftDraftWeight(6, true)
}
