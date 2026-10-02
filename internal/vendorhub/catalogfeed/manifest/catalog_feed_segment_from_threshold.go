package manifest

import (
	disputethreshold "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/threshold"
)

func SummarizeDisputeThresholdsForSegment(items []*disputethreshold.DisputeThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveCatalogFeedSegmentsFromThreshold(items []*disputethreshold.DisputeThreshold) []*CatalogFeedSegment {
	out := []*CatalogFeedSegment{}
	for _, item := range items {
		derived := NewCatalogFeedSegment(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ResolveCatalogFeedSegment(item *CatalogFeedSegment) float64 {
	return disputethreshold.GlobalDisputeOverrideWeight(2, true)
}
