package budget

import (
	disputedisputesummary "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/disputesummary"
)

func SummarizeDisputeRollupsForAgreement(items []*disputedisputesummary.DisputeRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveRegionalOnboardingAgreementsFromRollup(items []*disputedisputesummary.DisputeRollup) []*RegionalOnboardingAgreement {
	out := []*RegionalOnboardingAgreement{}
	for _, item := range items {
		derived := NewRegionalOnboardingAgreement(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleRegionalOnboardingAgreement(item *RegionalOnboardingAgreement) float64 {
	return disputedisputesummary.LegacyDisputeSummaryWeight(9, true)
}
