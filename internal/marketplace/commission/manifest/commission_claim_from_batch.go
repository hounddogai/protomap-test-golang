package manifest

import (
	feeprofile "github.com/hounddogai/protomap-test-golang/internal/marketplace/fee/profile"
)

func SummarizeFeeBatchesForClaim(items []*feeprofile.FeeBatch) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveCommissionClaimsFromBatch(items []*feeprofile.FeeBatch) []*CommissionClaim {
	out := []*CommissionClaim{}
	for _, item := range items {
		derived := NewCommissionClaim(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveCommissionClaim(item *CommissionClaim) string {
	return feeprofile.ClassifyFeeBatch(item.NetLoad())
}
