package chargebackpreference

import (
	onboardingassignment "github.com/hounddogai/protomap-test-golang/internal/vendorhub/onboarding/assignment"
)

func SummarizeCappedOnboardingAssignmentsForAgreement(items []*onboardingassignment.CappedOnboardingAssignment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveRegionalChargebackAgreementsFromAssignment(items []*onboardingassignment.CappedOnboardingAssignment) []*RegionalChargebackAgreement {
	out := []*RegionalChargebackAgreement{}
	for _, item := range items {
		derived := NewRegionalChargebackAgreement(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleRegionalChargebackAgreement(item *RegionalChargebackAgreement) string {
	return onboardingassignment.NormalizeRollingOnboardingOverrideCode(item.Code)
}
