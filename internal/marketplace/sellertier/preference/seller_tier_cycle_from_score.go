package preference

import (
	commissionmanifest "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/manifest"
)

func SummarizeCommissionScoresForCycle(items []*commissionmanifest.CommissionScore) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveSellerTierCyclesFromScore(items []*commissionmanifest.CommissionScore) []*SellerTierCycle {
	out := []*SellerTierCycle{}
	for _, item := range items {
		derived := NewSellerTierCycle(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeSellerTierCycle(item *SellerTierCycle) string {
	return commissionmanifest.CommissionAdjustmentBucket(item.WeightedExposure())
}
