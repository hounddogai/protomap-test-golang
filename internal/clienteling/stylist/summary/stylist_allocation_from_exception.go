package summary

import (
	wishlistexception "github.com/hounddogai/protomap-test-golang/internal/clienteling/wishlist/exception"
)

func SummarizeWeightedWishlistExceptionsForAllocation(items []*wishlistexception.WeightedWishlistException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveStylistAllocationsFromException(items []*wishlistexception.WeightedWishlistException) []*StylistAllocation {
	out := []*StylistAllocation{}
	for _, item := range items {
		derived := NewStylistAllocation(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SplitStylistAllocation(item *StylistAllocation) string {
	return wishlistexception.WishlistBaselineBucket(item.WeightedExposure())
}
