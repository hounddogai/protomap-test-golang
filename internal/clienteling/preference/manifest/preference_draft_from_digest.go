package manifest

import (
	lookbookprofile "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/profile"
)

func SummarizeLookbookDigestsForDraft(items []*lookbookprofile.LookbookDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DerivePreferenceDraftsFromDigest(items []*lookbookprofile.LookbookDigest) []*PreferenceDraft {
	out := []*PreferenceDraft{}
	for _, item := range items {
		derived := NewPreferenceDraft(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankPreferenceDraft(item *PreferenceDraft) string {
	return lookbookprofile.ClassifyDefaultLookbookThreshold(item.EffectiveLoad())
}
