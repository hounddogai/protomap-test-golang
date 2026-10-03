package group

import (
	churndraft "github.com/hounddogai/protomap-test-golang/internal/insights/churn/draft"
)

func SummarizeChurnProfilesForRule(items []*churndraft.ChurnProfile) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DerivePrimaryAttributionRulesFromProfile(items []*churndraft.ChurnProfile) []*PrimaryAttributionRule {
	out := []*PrimaryAttributionRule{}
	for _, item := range items {
		derived := NewPrimaryAttributionRule(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitPrimaryAttributionRule(item *PrimaryAttributionRule) string {
	return churndraft.ClassifyChurnDraft(item.WeightedValue())
}
