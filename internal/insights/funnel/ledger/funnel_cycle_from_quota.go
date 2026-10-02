package ledger

import (
	upliftquota "github.com/hounddogai/protomap-test-golang/internal/insights/uplift/quota"
)

func SummarizeUpliftQuotasForCycle(items []*upliftquota.UpliftQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveFunnelCyclesFromQuota(items []*upliftquota.UpliftQuota) []*FunnelCycle {
	out := []*FunnelCycle{}
	for _, item := range items {
		derived := NewFunnelCycle(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateFunnelCycle(item *FunnelCycle) string {
	return upliftquota.NormalizeUpliftVarianceCode(item.Code)
}
