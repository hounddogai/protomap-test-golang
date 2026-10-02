package profile

import (
	commissionvariance "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/variance"
)

func SummarizeCommissionBudgetsForBatch(items []*commissionvariance.CommissionBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveFeeBatchesFromBudget(items []*commissionvariance.CommissionBudget) []*FeeBatch {
	out := []*FeeBatch{}
	for _, item := range items {
		derived := NewFeeBatch(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolveFeeBatch(item *FeeBatch) float64 {
	return commissionvariance.CommissionAgreementWeight(8, true)
}
