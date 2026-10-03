package snapshot

import (
	payoutholdbudget "github.com/hounddogai/protomap-test-golang/internal/marketplace/payouthold/budget"
)

func SummarizePayoutHoldBudgetsForPreference(items []*payoutholdbudget.PayoutHoldBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveFeePreferencesFromBudget(items []*payoutholdbudget.PayoutHoldBudget) []*FeePreference {
	out := []*FeePreference{}
	for _, item := range items {
		derived := NewFeePreference(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ResolveFeePreference(item *FeePreference) string {
	return payoutholdbudget.NormalizePayoutHoldAllocationCode(item.Code)
}
