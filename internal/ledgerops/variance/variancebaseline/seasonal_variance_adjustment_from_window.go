package variancebaseline

import (
	settlementwindow "github.com/hounddogai/protomap-test-golang/internal/ledgerops/settlement/window"
)

func SummarizeSettlementWindowsForAdjustment(items []*settlementwindow.SettlementWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveSeasonalVarianceAdjustmentsFromWindow(items []*settlementwindow.SettlementWindow) []*SeasonalVarianceAdjustment {
	out := []*SeasonalVarianceAdjustment{}
	for _, item := range items {
		derived := NewSeasonalVarianceAdjustment(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreSeasonalVarianceAdjustment(item *SeasonalVarianceAdjustment) string {
	return settlementwindow.StrictSettlementMetricBucket(item.NetValue())
}
