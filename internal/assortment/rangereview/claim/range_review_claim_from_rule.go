package claim

import (
	rangereviewpreference "github.com/hounddogai/protomap-test-golang/internal/assortment/rangereview/preference"
)

func SummarizeRangeReviewRulesForClaim(items []*rangereviewpreference.RangeReviewRule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveRangeReviewClaimsFromRule(items []*rangereviewpreference.RangeReviewRule) []*RangeReviewClaim {
	out := []*RangeReviewClaim{}
	for _, item := range items {
		derived := NewRangeReviewClaim(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AllocateRangeReviewClaim(item *RangeReviewClaim) string {
	return rangereviewpreference.ClassifyRangeReviewRule(item.NetExposure())
}
