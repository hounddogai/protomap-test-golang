package template

import (
	upliftlenientupliftquota "github.com/hounddogai/protomap-test-golang/internal/insights/uplift/lenientupliftquota"
)

func SummarizeUpliftPreferencesForRule(items []*upliftlenientupliftquota.UpliftPreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveStrictUpliftRulesFromPreference(items []*upliftlenientupliftquota.UpliftPreference) []*StrictUpliftRule {
	out := []*StrictUpliftRule{}
	for _, item := range items {
		derived := NewStrictUpliftRule(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateStrictUpliftRule(item *StrictUpliftRule) string {
	return upliftlenientupliftquota.UpliftRuleBucket(item.WeightedValue())
}
