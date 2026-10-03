package score

import (
	pricezonebatch "github.com/hounddogai/protomap-test-golang/internal/pricingops/pricezone/batch"
)

func SummarizePriceZoneLedgersForLedger(items []*pricezonebatch.PriceZoneLedger) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveCompetitorQuoteLedgersFromLedger(items []*pricezonebatch.PriceZoneLedger) []*CompetitorQuoteLedger {
	out := []*CompetitorQuoteLedger{}
	for _, item := range items {
		derived := NewCompetitorQuoteLedger(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeCompetitorQuoteLedger(item *CompetitorQuoteLedger) float64 {
	return pricezonebatch.PriceZoneBatchWeight(6, true)
}
