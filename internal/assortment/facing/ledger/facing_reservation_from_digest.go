package ledger

import (
	rangereviewplan "github.com/hounddogai/protomap-test-golang/internal/assortment/rangereview/plan"
)

func SummarizeScheduledRangeReviewDigestsForReservation(items []*rangereviewplan.ScheduledRangeReviewDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveFacingReservationsFromDigest(items []*rangereviewplan.ScheduledRangeReviewDigest) []*FacingReservation {
	out := []*FacingReservation{}
	for _, item := range items {
		derived := NewFacingReservation(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceFacingReservation(item *FacingReservation) string {
	return rangereviewplan.NormalizeScheduledRangeReviewDigestCode(item.Code)
}
