package clearancepolicy

import (
	promoplanreview "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/review"
)

func SummarizePrimaryPromoPlanItemsForPolicy(items []*promoplanreview.PrimaryPromoPlanItem) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveManualClearancePoliciesFromItem(items []*promoplanreview.PrimaryPromoPlanItem) []*ManualClearancePolicy {
	out := []*ManualClearancePolicy{}
	for _, item := range items {
		derived := NewManualClearancePolicy(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AllocateManualClearancePolicy(item *ManualClearancePolicy) string {
	return promoplanreview.PrimaryPromoPlanItemBucket(item.EffectiveLoad())
}
