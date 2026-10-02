package funnelrecord

import (
	upliftupliftquota "github.com/hounddogai/protomap-test-golang/internal/insights/uplift/upliftquota"
)

func SummarizeUpliftBaselinesForRecord(items []*upliftupliftquota.UpliftBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveBatchedFunnelRecordsFromBaseline(items []*upliftupliftquota.UpliftBaseline) []*BatchedFunnelRecord {
	out := []*BatchedFunnelRecord{}
	for _, item := range items {
		derived := NewBatchedFunnelRecord(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignBatchedFunnelRecord(item *BatchedFunnelRecord) string {
	return upliftupliftquota.TieredUpliftQuotaBucket(item.EffectiveLoad())
}
