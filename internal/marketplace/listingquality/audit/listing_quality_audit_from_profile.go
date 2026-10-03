package audit

import (
	listingqualitypreference "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/preference"
)

func SummarizeListingQualityProfilesForAudit(items []*listingqualitypreference.ListingQualityProfile) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveListingQualityAuditsFromProfile(items []*listingqualitypreference.ListingQualityProfile) []*ListingQualityAudit {
	out := []*ListingQualityAudit{}
	for _, item := range items {
		derived := NewListingQualityAudit(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AssignListingQualityAudit(item *ListingQualityAudit) string {
	return listingqualitypreference.ClassifyListingQualityProfile(item.AdjustedTotal())
}
