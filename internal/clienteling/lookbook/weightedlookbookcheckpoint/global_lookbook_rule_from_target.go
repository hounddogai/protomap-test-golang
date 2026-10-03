package weightedlookbookcheckpoint

import (
	preferencetieredpreferenceestimate "github.com/hounddogai/protomap-test-golang/internal/clienteling/preference/tieredpreferenceestimate"
	stylisttarget "github.com/hounddogai/protomap-test-golang/internal/clienteling/stylist/target"
)

func SummarizePreferenceTargetsForRule(items []*preferencetieredpreferenceestimate.PreferenceTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveGlobalLookbookRulesFromTarget(items []*preferencetieredpreferenceestimate.PreferenceTarget) []*GlobalLookbookRule {
	out := []*GlobalLookbookRule{}
	for _, item := range items {
		derived := NewGlobalLookbookRule(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileGlobalLookbookRule(item *GlobalLookbookRule) string {
	return preferencetieredpreferenceestimate.PreferenceTargetBucket(item.EffectiveVolume())
}

func SummarizeRollingStylistTargetsForRule(items []*stylisttarget.RollingStylistTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveGlobalLookbookRulesFromTargetExtra(items []*stylisttarget.RollingStylistTarget) []*GlobalLookbookRule {
	out := []*GlobalLookbookRule{}
	for _, item := range items {
		derived := NewGlobalLookbookRule(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchGlobalLookbookRule(item *GlobalLookbookRule) string {
	return stylisttarget.ClassifyRollingStylistTarget(item.EffectiveVolume())
}
