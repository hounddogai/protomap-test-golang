package zonesegment

import (
	promoplanplanprofile "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/planprofile"
)

func SummarizeAdaptivePromoPlanWindowsForQuota(items []*promoplanplanprofile.AdaptivePromoPlanWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveTieredPriceZoneQuotasFromWindow(items []*promoplanplanprofile.AdaptivePromoPlanWindow) []*TieredPriceZoneQuota {
	out := []*TieredPriceZoneQuota{}
	for _, item := range items {
		derived := NewTieredPriceZoneQuota(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScoreTieredPriceZoneQuota(item *TieredPriceZoneQuota) string {
	return promoplanplanprofile.NormalizeFallbackPromoPlanProfileCode(item.Code)
}
