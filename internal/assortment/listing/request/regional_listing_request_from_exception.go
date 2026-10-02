package request

import (
	listingexception "github.com/hounddogai/protomap-test-golang/internal/assortment/listing/exception"
)

func SummarizeListingExceptionsForRequest(items []*listingexception.ListingException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveRegionalListingRequestsFromException(items []*listingexception.ListingException) []*RegionalListingRequest {
	out := []*RegionalListingRequest{}
	for _, item := range items {
		derived := NewRegionalListingRequest(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceRegionalListingRequest(item *RegionalListingRequest) string {
	return listingexception.ClassifyListingException(item.EffectiveExposure())
}
