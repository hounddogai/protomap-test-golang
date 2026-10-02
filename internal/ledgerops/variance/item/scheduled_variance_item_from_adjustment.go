package item

import (
	accrualmanifest "github.com/hounddogai/protomap-test-golang/internal/ledgerops/accrual/manifest"
)

func SummarizeWeightedAccrualAdjustmentsForItem(items []*accrualmanifest.WeightedAccrualAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, itemValue := range items {
		if itemValue.IsTerminal() {
			continue
		}
		totals[itemValue.GroupKey()] += itemValue.WeightedVolume()
	}
	return totals
}

func DeriveScheduledVarianceItemsFromAdjustment(items []*accrualmanifest.WeightedAccrualAdjustment) []*ScheduledVarianceItem {
	out := []*ScheduledVarianceItem{}
	for _, itemValue := range items {
		derived := NewScheduledVarianceItem(itemValue.Code+"-plan", itemValue.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveScheduledVarianceItem(itemValue *ScheduledVarianceItem) float64 {
	return accrualmanifest.PrimaryAccrualAgreementWeight(1, true)
}
