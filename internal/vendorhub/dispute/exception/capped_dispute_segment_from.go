package exception

import (
	onboardingbundle "github.com/hounddogai/protomap-test-golang/internal/vendorhub/onboarding/bundle"
)

func SummarizeOnboardingPoliciesForSegment(items []*onboardingbundle.OnboardingPolicy) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveCappedDisputeSegmentsFromPolicy(items []*onboardingbundle.OnboardingPolicy) []*CappedDisputeSegment {
	out := []*CappedDisputeSegment{}
	for _, item := range items {
		derived := NewCappedDisputeSegment(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyCappedDisputeSegment(item *CappedDisputeSegment) string {
	return onboardingbundle.NormalizeOnboardingSnapshotCode(item.Code)
}
