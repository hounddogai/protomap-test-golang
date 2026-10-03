package estimate

import (
	onboardingbaseline "github.com/hounddogai/protomap-test-golang/internal/vendorhub/onboarding/baseline"
)

func SummarizeOnboardingManifestsForGroup(items []*onboardingbaseline.OnboardingManifest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveBatchedOnboardingGroupsFromManifest(items []*onboardingbaseline.OnboardingManifest) []*BatchedOnboardingGroup {
	out := []*BatchedOnboardingGroup{}
	for _, item := range items {
		derived := NewBatchedOnboardingGroup(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyBatchedOnboardingGroupExtra(item *BatchedOnboardingGroup) float64 {
	return onboardingbaseline.OnboardingManifestWeight(5, true)
}
