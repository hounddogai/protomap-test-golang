package cycle

import (
	clearancebudget "github.com/hounddogai/protomap-test-golang/internal/pricingops/clearance/budget"
)

func SummarizeLegacyClearancePoliciesForCycle(items []*clearancebudget.LegacyClearancePolicy) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveCompetitorQuoteCyclesFromPolicy(items []*clearancebudget.LegacyClearancePolicy) []*CompetitorQuoteCycle {
	out := []*CompetitorQuoteCycle{}
	for _, item := range items {
		derived := NewCompetitorQuoteCycle(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateCompetitorQuoteCycle(item *CompetitorQuoteCycle) float64 {
	return clearancebudget.LegacyClearancePolicyWeight(4, true)
}
