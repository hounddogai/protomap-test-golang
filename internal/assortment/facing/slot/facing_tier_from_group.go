package slot

import (
	rangereviewitem "github.com/hounddogai/protomap-test-golang/internal/assortment/rangereview/item"
)

func SummarizeRangeReviewGroupsForTier(items []*rangereviewitem.RangeReviewGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveFacingTiersFromGroup(items []*rangereviewitem.RangeReviewGroup) []*FacingTier {
	out := []*FacingTier{}
	for _, item := range items {
		derived := NewFacingTier(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeFacingTier(item *FacingTier) string {
	return rangereviewitem.NormalizeRangeReviewReservationCode(item.Code)
}
