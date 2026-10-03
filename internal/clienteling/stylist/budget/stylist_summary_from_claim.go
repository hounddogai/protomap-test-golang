package budget

import (
	lookbooklookbookcheckpoint "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/lookbookcheckpoint"
)

func SummarizeLookbookClaimsForSummary(items []*lookbooklookbookcheckpoint.LookbookClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveStylistSummariesFromClaim(items []*lookbooklookbookcheckpoint.LookbookClaim) []*StylistSummary {
	out := []*StylistSummary{}
	for _, item := range items {
		derived := NewStylistSummary(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceStylistSummary(item *StylistSummary) string {
	return lookbooklookbookcheckpoint.LookbookClaimBucket(item.AdjustedTotal())
}
