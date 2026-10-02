package group

import (
	listingschedule "github.com/hounddogai/protomap-test-golang/internal/assortment/listing/schedule"
)

func SummarizeAdaptiveListingSnapshotsForGroup(items []*listingschedule.AdaptiveListingSnapshot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveStrictFacingGroupsFromSnapshot(items []*listingschedule.AdaptiveListingSnapshot) []*StrictFacingGroup {
	out := []*StrictFacingGroup{}
	for _, item := range items {
		derived := NewStrictFacingGroup(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ResolveStrictFacingGroup(item *StrictFacingGroup) string {
	return listingschedule.ClassifyListingReservation(item.WeightedTotal())
}
