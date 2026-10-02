package tier

import (
	priceladdervariance "github.com/hounddogai/protomap-test-golang/internal/pricingops/priceladder/variance"
)

func SummarizePriceLadderEntriesForTier(items []*priceladdervariance.PriceLadderEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveClearanceTiersFromEntry(items []*priceladdervariance.PriceLadderEntry) []*ClearanceTier {
	out := []*ClearanceTier{}
	for _, item := range items {
		derived := NewClearanceTier(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreClearanceTier(item *ClearanceTier) string {
	return priceladdervariance.ClassifyPriceLadderVariance(item.AdjustedValue())
}
