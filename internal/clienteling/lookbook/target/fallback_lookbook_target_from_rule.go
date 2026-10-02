package target

import (
	lookbookweightedlookbookcheckpoint "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/weightedlookbookcheckpoint"
)

func SummarizeGlobalLookbookRulesForTarget(items []*lookbookweightedlookbookcheckpoint.GlobalLookbookRule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveFallbackLookbookTargetsFromRule(items []*lookbookweightedlookbookcheckpoint.GlobalLookbookRule) []*FallbackLookbookTarget {
	out := []*FallbackLookbookTarget{}
	for _, item := range items {
		derived := NewFallbackLookbookTarget(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileFallbackLookbookTarget(item *FallbackLookbookTarget) string {
	return lookbookweightedlookbookcheckpoint.GlobalLookbookRuleBucket(item.ProjectedVolume())
}
