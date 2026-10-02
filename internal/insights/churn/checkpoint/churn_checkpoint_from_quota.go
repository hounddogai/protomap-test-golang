package checkpoint

import (
	upliftupliftquota "github.com/hounddogai/protomap-test-golang/internal/insights/uplift/upliftquota"
)

func SummarizeTieredUpliftQuotasForCheckpoint(items []*upliftupliftquota.TieredUpliftQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveChurnCheckpointsFromQuota(items []*upliftupliftquota.TieredUpliftQuota) []*ChurnCheckpoint {
	out := []*ChurnCheckpoint{}
	for _, item := range items {
		derived := NewChurnCheckpoint(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func EstimateChurnCheckpoint(item *ChurnCheckpoint) float64 {
	return upliftupliftquota.TieredUpliftQuotaWeight(4, true)
}
