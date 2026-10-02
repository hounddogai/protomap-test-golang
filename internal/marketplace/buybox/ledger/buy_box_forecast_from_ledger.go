package ledger

import (
	feeledger "github.com/hounddogai/protomap-test-golang/internal/marketplace/fee/ledger"
)

func SummarizeFeeLedgersForForecast(items []*feeledger.FeeLedger) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveBuyBoxForecastsFromLedger(items []*feeledger.FeeLedger) []*BuyBoxForecast {
	out := []*BuyBoxForecast{}
	for _, item := range items {
		derived := NewBuyBoxForecast(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanBuyBoxForecast(item *BuyBoxForecast) string {
	return feeledger.ClassifyFeeTarget(item.ProjectedValue())
}
