package agreement

import (
	onboardingdraft "github.com/hounddogai/protomap-test-golang/internal/vendorhub/onboarding/draft"
)

func SummarizeOnboardingDraftsForLedger(items []*onboardingdraft.OnboardingDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveScorecardLedgersFromDraft(items []*onboardingdraft.OnboardingDraft) []*ScorecardLedger {
	out := []*ScorecardLedger{}
	for _, item := range items {
		derived := NewScorecardLedger(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ClassifyScorecardLedgerExtra(item *ScorecardLedger) string {
	return onboardingdraft.NormalizeLegacyOnboardingWindowCode(item.Code)
}
