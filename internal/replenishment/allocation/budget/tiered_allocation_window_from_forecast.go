package budget

import (
	demandgroup "github.com/hounddogai/protomap-test-golang/internal/replenishment/demand/group"
)

func SummarizeLenientDemandForecastsForWindow(items []*demandgroup.LenientDemandForecast) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveTieredAllocationWindowsFromForecast(items []*demandgroup.LenientDemandForecast) []*TieredAllocationWindow {
	out := []*TieredAllocationWindow{}
	for _, item := range items {
		derived := NewTieredAllocationWindow(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyTieredAllocationWindow(item *TieredAllocationWindow) string {
	return demandgroup.GlobalDemandDigestBucket(item.EffectiveVolume())
}
