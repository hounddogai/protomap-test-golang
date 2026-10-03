package review

import (
	onboardingdraft "github.com/hounddogai/protomap-test-golang/internal/vendorhub/onboarding/draft"
)

func SummarizeOnboardingDraftsForEntry(items []*onboardingdraft.OnboardingDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveCatalogFeedEntriesFromDraft(items []*onboardingdraft.OnboardingDraft) []*CatalogFeedEntry {
	out := []*CatalogFeedEntry{}
	for _, item := range items {
		derived := NewCatalogFeedEntry(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanCatalogFeedEntry(item *CatalogFeedEntry) string {
	return onboardingdraft.NormalizeLegacyOnboardingWindowCode(item.Code)
}
