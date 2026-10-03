package zoneassignment

import (
	pricezoneledger "github.com/hounddogai/protomap-test-golang/internal/pricingops/pricezone/ledger"
)

func SummarizePriceZoneQuotasForQuota(items []*pricezoneledger.PriceZoneQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveRollingPriceZoneQuotasFromQuota(items []*pricezoneledger.PriceZoneQuota) []*RollingPriceZoneQuota {
	out := []*RollingPriceZoneQuota{}
	for _, item := range items {
		derived := NewRollingPriceZoneQuota(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleRollingPriceZoneQuota(item *RollingPriceZoneQuota) float64 {
	return pricezoneledger.PriceZoneCycleWeight(3, true)
}
