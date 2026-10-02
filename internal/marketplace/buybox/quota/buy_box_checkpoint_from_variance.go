package quota

import (
	listingqualityaudit "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/audit"
)

func SummarizeListingQualityVariancesForCheckpoint(items []*listingqualityaudit.ListingQualityVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveBuyBoxCheckpointsFromVariance(items []*listingqualityaudit.ListingQualityVariance) []*BuyBoxCheckpoint {
	out := []*BuyBoxCheckpoint{}
	for _, item := range items {
		derived := NewBuyBoxCheckpoint(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateBuyBoxCheckpoint(item *BuyBoxCheckpoint) float64 {
	return listingqualityaudit.ListingQualityAuditWeight(7, true)
}
