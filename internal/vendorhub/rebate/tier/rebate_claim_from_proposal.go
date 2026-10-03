package tier

import (
	onboardingmanifest "github.com/hounddogai/protomap-test-golang/internal/vendorhub/onboarding/manifest"
)

func SummarizeOnboardingProposalsForClaim(items []*onboardingmanifest.OnboardingProposal) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveRebateClaimsFromProposal(items []*onboardingmanifest.OnboardingProposal) []*RebateClaim {
	out := []*RebateClaim{}
	for _, item := range items {
		derived := NewRebateClaim(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceRebateClaim(item *RebateClaim) string {
	return onboardingmanifest.ClassifyLegacyOnboardingManifest(item.MeasuredValue())
}
