package recorditem

import (
	onboardingagreement "github.com/hounddogai/protomap-test-golang/internal/vendorhub/onboarding/agreement"
)

func SummarizeOnboardingAgreementsForRecord(items []*onboardingagreement.OnboardingAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveSeasonalRebateRecordsFromAgreement(items []*onboardingagreement.OnboardingAgreement) []*SeasonalRebateRecord {
	out := []*SeasonalRebateRecord{}
	for _, item := range items {
		derived := NewSeasonalRebateRecord(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchSeasonalRebateRecord(item *SeasonalRebateRecord) float64 {
	return onboardingagreement.PendingOnboardingRuleWeight(5, true)
}
