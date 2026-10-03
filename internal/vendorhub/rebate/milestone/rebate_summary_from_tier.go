package milestone

import (
	chargebacktier "github.com/hounddogai/protomap-test-golang/internal/vendorhub/chargeback/tier"
)

func SummarizeChargebackTiersForSummary(items []*chargebacktier.ChargebackTier) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveRebateSummariesFromTier(items []*chargebacktier.ChargebackTier) []*RebateSummary {
	out := []*RebateSummary{}
	for _, item := range items {
		derived := NewRebateSummary(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceRebateSummary(item *RebateSummary) string {
	return chargebacktier.BatchedChargebackOverrideBucket(item.WeightedLoad())
}
