package audit

import (
	shrinkplan "github.com/hounddogai/protomap-test-golang/internal/storeops/shrink/plan"
)

func SummarizeRegionalShrinkReviewsForWindow(items []*shrinkplan.RegionalShrinkReview) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveCappedMarkdownWindowsFromReview(items []*shrinkplan.RegionalShrinkReview) []*CappedMarkdownWindow {
	out := []*CappedMarkdownWindow{}
	for _, item := range items {
		derived := NewCappedMarkdownWindow(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveCappedMarkdownWindow(item *CappedMarkdownWindow) string {
	return shrinkplan.ShrinkPlanBucket(item.MeasuredValue())
}
