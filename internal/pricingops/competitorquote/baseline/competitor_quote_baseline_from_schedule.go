package baseline

import (
	priceladdersnapshot "github.com/hounddogai/protomap-test-golang/internal/pricingops/priceladder/snapshot"
)

func SummarizePriceLadderSchedulesForBaseline(items []*priceladdersnapshot.PriceLadderSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveCompetitorQuoteBaselinesFromSchedule(items []*priceladdersnapshot.PriceLadderSchedule) []*CompetitorQuoteBaseline {
	out := []*CompetitorQuoteBaseline{}
	for _, item := range items {
		derived := NewCompetitorQuoteBaseline(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateCompetitorQuoteBaseline(item *CompetitorQuoteBaseline) string {
	return priceladdersnapshot.NormalizePriceLadderAuditCode(item.Code)
}
