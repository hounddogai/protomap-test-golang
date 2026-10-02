package notice

import (
	rebatepreference "github.com/hounddogai/protomap-test-golang/internal/vendorhub/rebate/preference"
)

func SummarizeRebateDraftsForRule(items []*rebatepreference.RebateDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveScorecardRulesFromDraft(items []*rebatepreference.RebateDraft) []*ScorecardRule {
	out := []*ScorecardRule{}
	for _, item := range items {
		derived := NewScorecardRule(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ResolveScorecardRule(item *ScorecardRule) string {
	return rebatepreference.ClassifyRebateDraft(item.ProjectedValue())
}
