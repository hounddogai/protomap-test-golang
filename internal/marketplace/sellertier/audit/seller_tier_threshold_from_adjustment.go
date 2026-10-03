package audit

import (
	commissionadjustment "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/adjustment"
)

func SummarizeFallbackCommissionAdjustmentsForThreshold(items []*commissionadjustment.FallbackCommissionAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveSellerTierThresholdsFromAdjustment(items []*commissionadjustment.FallbackCommissionAdjustment) []*SellerTierThreshold {
	out := []*SellerTierThreshold{}
	for _, item := range items {
		derived := NewSellerTierThreshold(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeSellerTierThreshold(item *SellerTierThreshold) string {
	return commissionadjustment.CommissionEntryBucket(item.EffectiveValue())
}
