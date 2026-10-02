package draft

import (
	shipfromstoreslot "github.com/hounddogai/protomap-test-golang/internal/omnichannel/shipfromstore/slot"
)

func SummarizeShipFromStoreSummariesForForecast(items []*shipfromstoreslot.ShipFromStoreSummary) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveDefaultEndlessAisleForecastsFromSummary(items []*shipfromstoreslot.ShipFromStoreSummary) []*DefaultEndlessAisleForecast {
	out := []*DefaultEndlessAisleForecast{}
	for _, item := range items {
		derived := NewDefaultEndlessAisleForecast(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScoreDefaultEndlessAisleForecast(item *DefaultEndlessAisleForecast) string {
	return shipfromstoreslot.ClassifyShipFromStoreWindow(item.EffectiveValue())
}
