package proposal

import (
	commissionrequest "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/request"
)

func SummarizeCommissionRequestsForClaim(items []*commissionrequest.CommissionRequest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DerivePrimaryCommissionClaimsFromRequest(items []*commissionrequest.CommissionRequest) []*PrimaryCommissionClaim {
	out := []*PrimaryCommissionClaim{}
	for _, item := range items {
		derived := NewPrimaryCommissionClaim(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankPrimaryCommissionClaim(item *PrimaryCommissionClaim) string {
	return commissionrequest.NormalizeCommissionRequestCode(item.Code)
}
