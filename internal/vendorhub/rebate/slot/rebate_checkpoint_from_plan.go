package slot

import (
	onboardingreservation "github.com/hounddogai/protomap-test-golang/internal/vendorhub/onboarding/reservation"
)

func SummarizeOnboardingPlansForCheckpoint(items []*onboardingreservation.OnboardingPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveRebateCheckpointsFromPlan(items []*onboardingreservation.OnboardingPlan) []*RebateCheckpoint {
	out := []*RebateCheckpoint{}
	for _, item := range items {
		derived := NewRebateCheckpoint(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeRebateCheckpoint(item *RebateCheckpoint) string {
	return onboardingreservation.NormalizeOnboardingPlanCode(item.Code)
}
