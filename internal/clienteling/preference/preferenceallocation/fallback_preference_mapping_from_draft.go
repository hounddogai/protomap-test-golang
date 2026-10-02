package preferenceallocation

import (
	preferencemanifest "github.com/hounddogai/protomap-test-golang/internal/clienteling/preference/manifest"
)

func SummarizePreferenceDraftsForMapping(items []*preferencemanifest.PreferenceDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveFallbackPreferenceMappingsFromDraft(items []*preferencemanifest.PreferenceDraft) []*FallbackPreferenceMapping {
	out := []*FallbackPreferenceMapping{}
	for _, item := range items {
		derived := NewFallbackPreferenceMapping(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleFallbackPreferenceMapping(item *FallbackPreferenceMapping) float64 {
	return preferencemanifest.PreferenceMappingWeight(5, true)
}
