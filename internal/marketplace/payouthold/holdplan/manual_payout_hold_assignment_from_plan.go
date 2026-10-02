package holdplan

import (
	listingqualityallocation "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/allocation"
)

func SummarizeListingQualityPlansForAssignment(items []*listingqualityallocation.ListingQualityPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveManualPayoutHoldAssignmentsFromPlan(items []*listingqualityallocation.ListingQualityPlan) []*ManualPayoutHoldAssignment {
	out := []*ManualPayoutHoldAssignment{}
	for _, item := range items {
		derived := NewManualPayoutHoldAssignment(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeManualPayoutHoldAssignment(item *ManualPayoutHoldAssignment) string {
	return listingqualityallocation.ClassifyListingQualityPlan(item.NetVolume())
}
