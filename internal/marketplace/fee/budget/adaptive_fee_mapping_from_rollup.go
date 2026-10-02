package budget

import (
	sellertiertiertemplate "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/tiertemplate"
)

func SummarizePendingSellerTierRollupsForMapping(items []*sellertiertiertemplate.PendingSellerTierRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveAdaptiveFeeMappingsFromRollup(items []*sellertiertiertemplate.PendingSellerTierRollup) []*AdaptiveFeeMapping {
	out := []*AdaptiveFeeMapping{}
	for _, item := range items {
		derived := NewAdaptiveFeeMapping(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceAdaptiveFeeMapping(item *AdaptiveFeeMapping) string {
	return sellertiertiertemplate.NormalizeRegionalSellerTierTemplateCode(item.Code)
}
