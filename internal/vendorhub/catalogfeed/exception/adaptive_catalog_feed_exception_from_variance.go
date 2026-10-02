package exception

import (
	catalogfeedvariance "github.com/hounddogai/protomap-test-golang/internal/vendorhub/catalogfeed/variance"
)

func SummarizeCatalogFeedVariancesForException(items []*catalogfeedvariance.CatalogFeedVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveAdaptiveCatalogFeedExceptionsFromVariance(items []*catalogfeedvariance.CatalogFeedVariance) []*AdaptiveCatalogFeedException {
	out := []*AdaptiveCatalogFeedException{}
	for _, item := range items {
		derived := NewAdaptiveCatalogFeedException(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitAdaptiveCatalogFeedException(item *AdaptiveCatalogFeedException) string {
	return catalogfeedvariance.ClassifyCatalogFeedSnapshot(item.EffectiveValue())
}
