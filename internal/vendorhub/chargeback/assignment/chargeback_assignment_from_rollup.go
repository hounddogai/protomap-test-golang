package assignment

import (
	onboardingbaseline "github.com/hounddogai/protomap-test-golang/internal/vendorhub/onboarding/baseline"
)

func SummarizeOnboardingRollupsForAssignment(items []*onboardingbaseline.OnboardingRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveChargebackAssignmentsFromRollup(items []*onboardingbaseline.OnboardingRollup) []*ChargebackAssignment {
	out := []*ChargebackAssignment{}
	for _, item := range items {
		derived := NewChargebackAssignment(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyChargebackAssignment(item *ChargebackAssignment) string {
	return onboardingbaseline.ClassifyOnboardingSlot(item.WeightedExposure())
}
