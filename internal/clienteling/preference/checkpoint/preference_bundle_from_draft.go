package checkpoint

import (
	lookbookdraft "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/draft"
)

func SummarizeLookbookDraftsForBundle(items []*lookbookdraft.LookbookDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DerivePreferenceBundlesFromDraft(items []*lookbookdraft.LookbookDraft) []*PreferenceBundle {
	out := []*PreferenceBundle{}
	for _, item := range items {
		derived := NewPreferenceBundle(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputePreferenceBundle(item *PreferenceBundle) string {
	return lookbookdraft.ClassifyRollingLookbookAgreement(item.NetTotal())
}
