package agreement

import (
	cohortrollup "github.com/hounddogai/protomap-test-golang/internal/insights/cohort/rollup"
)

func SummarizeCohortAgreementsForPolicy(items []*cohortrollup.CohortAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveFunnelPoliciesFromAgreement(items []*cohortrollup.CohortAgreement) []*FunnelPolicy {
	out := []*FunnelPolicy{}
	for _, item := range items {
		derived := NewFunnelPolicy(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceFunnelPolicy(item *FunnelPolicy) string {
	return cohortrollup.NormalizeCohortMilestoneCode(item.Code)
}
