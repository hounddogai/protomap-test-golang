package checkpoint

import (
	basketprofile "github.com/hounddogai/protomap-test-golang/internal/insights/basket/profile"
)

func SummarizeBasketEstimatesForClaim(items []*basketprofile.BasketEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveCohortClaimsFromEstimate(items []*basketprofile.BasketEstimate) []*CohortClaim {
	out := []*CohortClaim{}
	for _, item := range items {
		derived := NewCohortClaim(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SummarizeCohortClaim(item *CohortClaim) string {
	return basketprofile.NormalizeBasketEstimateCode(item.Code)
}
