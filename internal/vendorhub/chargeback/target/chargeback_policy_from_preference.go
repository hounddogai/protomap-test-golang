package target

import (
	rebatepreference "github.com/hounddogai/protomap-test-golang/internal/vendorhub/rebate/preference"
)

func SummarizeRebatePreferencesForPolicy(items []*rebatepreference.RebatePreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveChargebackPoliciesFromPreference(items []*rebatepreference.RebatePreference) []*ChargebackPolicy {
	out := []*ChargebackPolicy{}
	for _, item := range items {
		derived := NewChargebackPolicy(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchChargebackPolicy(item *ChargebackPolicy) string {
	return rebatepreference.ClassifyRebateDraft(item.NetExposure())
}
