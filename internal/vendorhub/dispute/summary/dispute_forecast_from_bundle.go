package summary

import (
	catalogfeedbundle "github.com/hounddogai/protomap-test-golang/internal/vendorhub/catalogfeed/bundle"
)

func SummarizeCatalogFeedBundlesForForecast(items []*catalogfeedbundle.CatalogFeedBundle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveDisputeForecastsFromBundle(items []*catalogfeedbundle.CatalogFeedBundle) []*DisputeForecast {
	out := []*DisputeForecast{}
	for _, item := range items {
		derived := NewDisputeForecast(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AllocateDisputeForecast(item *DisputeForecast) string {
	return catalogfeedbundle.LegacyCatalogFeedProfileBucket(item.EffectiveLoad())
}
