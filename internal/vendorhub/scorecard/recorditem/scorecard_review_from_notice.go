package recorditem

import (
	onboardingvariance "github.com/hounddogai/protomap-test-golang/internal/vendorhub/onboarding/variance"
)

func SummarizeStrictOnboardingNoticesForReview(items []*onboardingvariance.StrictOnboardingNotice) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveScorecardReviewsFromNotice(items []*onboardingvariance.StrictOnboardingNotice) []*ScorecardReview {
	out := []*ScorecardReview{}
	for _, item := range items {
		derived := NewScorecardReview(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileScorecardReview(item *ScorecardReview) float64 {
	return onboardingvariance.OnboardingReviewWeight(5, true)
}
