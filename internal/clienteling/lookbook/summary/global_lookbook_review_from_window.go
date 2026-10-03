package summary

import (
	lookbookdigest "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/digest"
)

func SummarizeLookbookWindowsForReview(items []*lookbookdigest.LookbookWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveGlobalLookbookReviewsFromWindow(items []*lookbookdigest.LookbookWindow) []*GlobalLookbookReview {
	out := []*GlobalLookbookReview{}
	for _, item := range items {
		derived := NewGlobalLookbookReview(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateGlobalLookbookReview(item *GlobalLookbookReview) string {
	return lookbookdigest.ClassifyRollingLookbookDigest(item.ProjectedTotal())
}
