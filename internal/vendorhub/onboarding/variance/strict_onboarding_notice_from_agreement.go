package variance

import (
	disputecycle "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/cycle"
)

func SummarizeDisputeAgreementsForNotice(items []*disputecycle.DisputeAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveStrictOnboardingNoticesFromAgreement(items []*disputecycle.DisputeAgreement) []*StrictOnboardingNotice {
	out := []*StrictOnboardingNotice{}
	for _, item := range items {
		derived := NewStrictOnboardingNotice(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectStrictOnboardingNotice(item *StrictOnboardingNotice) string {
	return disputecycle.ClassifyDisputeCycle(item.NetTotal())
}
