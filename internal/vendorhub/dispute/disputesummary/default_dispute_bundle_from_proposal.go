package disputesummary

import (
	onboardingproposal "github.com/hounddogai/protomap-test-golang/internal/vendorhub/onboarding/proposal"
)

func SummarizeWeightedOnboardingProposalsForBundle(items []*onboardingproposal.WeightedOnboardingProposal) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveDefaultDisputeBundlesFromProposal(items []*onboardingproposal.WeightedOnboardingProposal) []*DefaultDisputeBundle {
	out := []*DefaultDisputeBundle{}
	for _, item := range items {
		derived := NewDefaultDisputeBundle(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileDefaultDisputeBundle(item *DefaultDisputeBundle) string {
	return onboardingproposal.ClassifyBatchedOnboardingRequest(item.MeasuredValue())
}
