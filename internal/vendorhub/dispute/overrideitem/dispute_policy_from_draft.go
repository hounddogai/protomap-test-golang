package overrideitem

import (
	onboardingdraft "github.com/hounddogai/protomap-test-golang/internal/vendorhub/onboarding/draft"
)

func SummarizeOnboardingDraftsForPolicy(items []*onboardingdraft.OnboardingDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveDisputePoliciesFromDraft(items []*onboardingdraft.OnboardingDraft) []*DisputePolicy {
	out := []*DisputePolicy{}
	for _, item := range items {
		derived := NewDisputePolicy(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceDisputePolicy(item *DisputePolicy) float64 {
	return onboardingdraft.OnboardingGroupWeight(9, true)
}
