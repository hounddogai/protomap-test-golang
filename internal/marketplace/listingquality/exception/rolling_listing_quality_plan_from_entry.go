package exception

import (
	commissionadjustment "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/adjustment"
)

func SummarizeCommissionEntriesForPlan(items []*commissionadjustment.CommissionEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveRollingListingQualityPlansFromEntry(items []*commissionadjustment.CommissionEntry) []*RollingListingQualityPlan {
	out := []*RollingListingQualityPlan{}
	for _, item := range items {
		derived := NewRollingListingQualityPlan(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveRollingListingQualityPlan(item *RollingListingQualityPlan) string {
	return commissionadjustment.CommissionEntryBucket(item.WeightedLoad())
}
