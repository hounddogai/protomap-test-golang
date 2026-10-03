package segment

import (
	outreachreview "github.com/hounddogai/protomap-test-golang/internal/clienteling/outreach/review"
)

func SummarizeOutreachReviewsForSegment(items []*outreachreview.OutreachReview) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveWishlistSegmentsFromReview(items []*outreachreview.OutreachReview) []*WishlistSegment {
	out := []*WishlistSegment{}
	for _, item := range items {
		derived := NewWishlistSegment(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchWishlistSegment(item *WishlistSegment) string {
	return outreachreview.ClassifyOutreachReview(item.MeasuredValue())
}
