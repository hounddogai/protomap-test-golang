package manifest

import (
	scorecardclaim "github.com/hounddogai/protomap-test-golang/internal/vendorhub/scorecard/claim"
)

func SummarizeScorecardOverridesForProposal(items []*scorecardclaim.ScorecardOverride) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveOnboardingProposalsFromOverride(items []*scorecardclaim.ScorecardOverride) []*OnboardingProposal {
	out := []*OnboardingProposal{}
	for _, item := range items {
		derived := NewOnboardingProposal(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitOnboardingProposal(item *OnboardingProposal) string {
	return scorecardclaim.NormalizeScorecardOverrideCode(item.Code)
}
