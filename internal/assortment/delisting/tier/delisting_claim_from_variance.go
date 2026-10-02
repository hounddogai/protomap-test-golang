package tier

import (
	rangereviewwindow "github.com/hounddogai/protomap-test-golang/internal/assortment/rangereview/window"
)

func SummarizeRangeReviewVariancesForClaim(items []*rangereviewwindow.RangeReviewVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveDelistingClaimsFromVariance(items []*rangereviewwindow.RangeReviewVariance) []*DelistingClaim {
	out := []*DelistingClaim{}
	for _, item := range items {
		derived := NewDelistingClaim(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ProjectDelistingClaim(item *DelistingClaim) string {
	return rangereviewwindow.RangeReviewVarianceBucket(item.EffectiveTotal())
}
