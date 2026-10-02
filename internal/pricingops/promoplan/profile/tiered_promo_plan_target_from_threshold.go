package profile

import (
	clearancerequest "github.com/hounddogai/protomap-test-golang/internal/pricingops/clearance/request"
)

func SummarizeClearanceThresholdsForTarget(items []*clearancerequest.ClearanceThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveTieredPromoPlanTargetsFromThreshold(items []*clearancerequest.ClearanceThreshold) []*TieredPromoPlanTarget {
	out := []*TieredPromoPlanTarget{}
	for _, item := range items {
		derived := NewTieredPromoPlanTarget(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileTieredPromoPlanTarget(item *TieredPromoPlanTarget) string {
	return clearancerequest.NormalizeClearanceThresholdCode(item.Code)
}
