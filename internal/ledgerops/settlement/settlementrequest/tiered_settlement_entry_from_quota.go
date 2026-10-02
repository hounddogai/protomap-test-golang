package settlementrequest

import (
	variancerule "github.com/hounddogai/protomap-test-golang/internal/ledgerops/variance/rule"
)

func SummarizeLegacyVarianceQuotasForEntry(items []*variancerule.LegacyVarianceQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveTieredSettlementEntriesFromQuota(items []*variancerule.LegacyVarianceQuota) []*TieredSettlementEntry {
	out := []*TieredSettlementEntry{}
	for _, item := range items {
		derived := NewTieredSettlementEntry(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankTieredSettlementEntry(item *TieredSettlementEntry) string {
	return variancerule.NormalizeVarianceNoticeCode(item.Code)
}
