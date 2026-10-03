package budget

import (
	listingaudit "github.com/hounddogai/protomap-test-golang/internal/assortment/listing/audit"
)

func SummarizeListingSnapshotsForLedger(items []*listingaudit.ListingSnapshot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveFacingLedgersFromSnapshot(items []*listingaudit.ListingSnapshot) []*FacingLedger {
	out := []*FacingLedger{}
	for _, item := range items {
		derived := NewFacingLedger(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanFacingLedger(item *FacingLedger) string {
	return listingaudit.NormalizeListingSnapshotCode(item.Code)
}
