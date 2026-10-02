package budget

import (
	preferenceagreement "github.com/hounddogai/protomap-test-golang/internal/clienteling/preference/agreement"
)

func SummarizePreferenceExceptionsForBudget(items []*preferenceagreement.PreferenceException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveLookbookBudgetsFromException(items []*preferenceagreement.PreferenceException) []*LookbookBudget {
	out := []*LookbookBudget{}
	for _, item := range items {
		derived := NewLookbookBudget(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func RankLookbookBudget(item *LookbookBudget) string {
	return preferenceagreement.NormalizeWeightedPreferenceBaselineCode(item.Code)
}
