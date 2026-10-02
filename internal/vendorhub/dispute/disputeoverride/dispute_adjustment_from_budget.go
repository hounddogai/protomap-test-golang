package disputeoverride

import (
	chargebackreview "github.com/hounddogai/protomap-test-golang/internal/vendorhub/chargeback/review"
)

func SummarizePrimaryChargebackBudgetsForAdjustment(items []*chargebackreview.PrimaryChargebackBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveDisputeAdjustmentsFromBudget(items []*chargebackreview.PrimaryChargebackBudget) []*DisputeAdjustment {
	out := []*DisputeAdjustment{}
	for _, item := range items {
		derived := NewDisputeAdjustment(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateDisputeAdjustment(item *DisputeAdjustment) string {
	return chargebackreview.NormalizeChargebackPlanCode(item.Code)
}
