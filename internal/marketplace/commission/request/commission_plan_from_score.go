package request

import (
	sellertieradjustment "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/adjustment"
)

func SummarizeBatchedSellerTierScoresForPlan(items []*sellertieradjustment.BatchedSellerTierScore) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveCommissionPlansFromScore(items []*sellertieradjustment.BatchedSellerTierScore) []*CommissionPlan {
	out := []*CommissionPlan{}
	for _, item := range items {
		derived := NewCommissionPlan(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolveCommissionPlan(item *CommissionPlan) string {
	return sellertieradjustment.ClassifySellerTierNotice(item.NetTotal())
}
