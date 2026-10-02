package agreement

import (
	onboardingreservation "github.com/hounddogai/protomap-test-golang/internal/vendorhub/onboarding/reservation"
)

func SummarizeOnboardingPlansForAgreement(items []*onboardingreservation.OnboardingPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveCatalogFeedAgreementsFromPlan(items []*onboardingreservation.OnboardingPlan) []*CatalogFeedAgreement {
	out := []*CatalogFeedAgreement{}
	for _, item := range items {
		derived := NewCatalogFeedAgreement(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreCatalogFeedAgreement(item *CatalogFeedAgreement) string {
	return onboardingreservation.OnboardingReservationBucket(item.ProjectedTotal())
}
