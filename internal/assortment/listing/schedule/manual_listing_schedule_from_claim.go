package schedule

import (
	rangereviewclaim "github.com/hounddogai/protomap-test-golang/internal/assortment/rangereview/claim"
)

func SummarizeDefaultRangeReviewClaimsForSchedule(items []*rangereviewclaim.DefaultRangeReviewClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveManualListingSchedulesFromClaim(items []*rangereviewclaim.DefaultRangeReviewClaim) []*ManualListingSchedule {
	out := []*ManualListingSchedule{}
	for _, item := range items {
		derived := NewManualListingSchedule(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignManualListingSchedule(item *ManualListingSchedule) float64 {
	return rangereviewclaim.DefaultRangeReviewClaimWeight(9, true)
}
