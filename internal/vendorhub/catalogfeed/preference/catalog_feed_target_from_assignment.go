package preference

import (
	onboardingassignment "github.com/hounddogai/protomap-test-golang/internal/vendorhub/onboarding/assignment"
)

func SummarizeCappedOnboardingAssignmentsForTarget(items []*onboardingassignment.CappedOnboardingAssignment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveCatalogFeedTargetsFromAssignment(items []*onboardingassignment.CappedOnboardingAssignment) []*CatalogFeedTarget {
	out := []*CatalogFeedTarget{}
	for _, item := range items {
		derived := NewCatalogFeedTarget(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceCatalogFeedTarget(item *CatalogFeedTarget) string {
	return onboardingassignment.RollingOnboardingOverrideBucket(item.AdjustedVolume())
}
