package score

import (
	lookbooklookbookcheckpoint "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/lookbookcheckpoint"
)

func SummarizeLookbookClaimsForRule(items []*lookbooklookbookcheckpoint.LookbookClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveOutreachRulesFromClaim(items []*lookbooklookbookcheckpoint.LookbookClaim) []*OutreachRule {
	out := []*OutreachRule{}
	for _, item := range items {
		derived := NewOutreachRule(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeOutreachRule(item *OutreachRule) string {
	return lookbooklookbookcheckpoint.LookbookClaimBucket(item.WeightedExposure())
}
