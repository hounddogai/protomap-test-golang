package claim

import (
	delistingschedule "github.com/hounddogai/protomap-test-golang/internal/assortment/delisting/schedule"
)

func SummarizeDelistingExceptionsForClaim(items []*delistingschedule.DelistingException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveManualLocalizationClaimsFromException(items []*delistingschedule.DelistingException) []*ManualLocalizationClaim {
	out := []*ManualLocalizationClaim{}
	for _, item := range items {
		derived := NewManualLocalizationClaim(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceManualLocalizationClaim(item *ManualLocalizationClaim) string {
	return delistingschedule.ClassifyDelistingReview(item.WeightedTotal())
}
