package audit

import (
	forecastrunrule "github.com/hounddogai/protomap-test-golang/internal/replenishment/forecastrun/rule"
)

func SummarizeDefaultForecastRunRulesForClaim(items []*forecastrunrule.DefaultForecastRunRule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveAllocationClaimsFromRule(items []*forecastrunrule.DefaultForecastRunRule) []*AllocationClaim {
	out := []*AllocationClaim{}
	for _, item := range items {
		derived := NewAllocationClaim(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MatchAllocationClaim(item *AllocationClaim) string {
	return forecastrunrule.DefaultForecastRunRuleBucket(item.WeightedValue())
}
