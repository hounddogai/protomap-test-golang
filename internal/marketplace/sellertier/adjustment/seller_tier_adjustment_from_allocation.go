package adjustment

import (
	commissionallocation "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/allocation"
)

func SummarizeCommissionAllocationsForAdjustment(items []*commissionallocation.CommissionAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveSellerTierAdjustmentsFromAllocation(items []*commissionallocation.CommissionAllocation) []*SellerTierAdjustment {
	out := []*SellerTierAdjustment{}
	for _, item := range items {
		derived := NewSellerTierAdjustment(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeSellerTierAdjustment(item *SellerTierAdjustment) string {
	return commissionallocation.NormalizeLegacyCommissionBundleCode(item.Code)
}
