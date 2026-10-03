package review

import (
	onboardingdraft "github.com/hounddogai/protomap-test-golang/internal/vendorhub/onboarding/draft"
)

func SummarizeOnboardingDraftsForReview(items []*onboardingdraft.OnboardingDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveChargebackReviewsFromDraft(items []*onboardingdraft.OnboardingDraft) []*ChargebackReview {
	out := []*ChargebackReview{}
	for _, item := range items {
		derived := NewChargebackReview(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleChargebackReview(item *ChargebackReview) string {
	return onboardingdraft.OnboardingNoticeBucket(item.EffectiveValue())
}
