package batch

import (
	priceladderthreshold "github.com/hounddogai/protomap-test-golang/internal/pricingops/priceladder/threshold"
)

func SummarizePriceLadderThresholdsForLedger(items []*priceladderthreshold.PriceLadderThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DerivePriceZoneLedgersFromThreshold(items []*priceladderthreshold.PriceLadderThreshold) []*PriceZoneLedger {
	out := []*PriceZoneLedger{}
	for _, item := range items {
		derived := NewPriceZoneLedger(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ClassifyPriceZoneLedgerExtra(item *PriceZoneLedger) string {
	return priceladderthreshold.ClassifyPriceLadderSummary(item.ProjectedVolume())
}
