package delistingtier

import (
	delistingpolicy "github.com/hounddogai/protomap-test-golang/internal/assortment/delisting/policy"
)

func SummarizeDelistingScoresForTier(items []*delistingpolicy.DelistingScore) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveScheduledDelistingTiersFromScore(items []*delistingpolicy.DelistingScore) []*ScheduledDelistingTier {
	out := []*ScheduledDelistingTier{}
	for _, item := range items {
		derived := NewScheduledDelistingTier(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceScheduledDelistingTier(item *ScheduledDelistingTier) string {
	return delistingpolicy.ClassifyDelistingSummary(item.EffectiveValue())
}
