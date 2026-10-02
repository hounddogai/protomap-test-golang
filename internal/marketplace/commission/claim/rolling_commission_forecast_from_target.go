package claim

import (
	sellertiertarget "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/target"
)

func SummarizeSellerTierTargetsForForecast(items []*sellertiertarget.SellerTierTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveRollingCommissionForecastsFromTarget(items []*sellertiertarget.SellerTierTarget) []*RollingCommissionForecast {
	out := []*RollingCommissionForecast{}
	for _, item := range items {
		derived := NewRollingCommissionForecast(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleRollingCommissionForecast(item *RollingCommissionForecast) string {
	return sellertiertarget.NormalizeSellerTierTargetCode(item.Code)
}
