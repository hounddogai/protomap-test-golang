package overrideitem

import (
	markdownprofile "github.com/hounddogai/protomap-test-golang/internal/storeops/markdown/profile"
)

func SummarizePrimaryMarkdownSegmentsForMetric(items []*markdownprofile.PrimaryMarkdownSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveHandoverMetricsFromSegment(items []*markdownprofile.PrimaryMarkdownSegment) []*HandoverMetric {
	out := []*HandoverMetric{}
	for _, item := range items {
		derived := NewHandoverMetric(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchHandoverMetric(item *HandoverMetric) string {
	return markdownprofile.MarkdownSegmentBucket(item.WeightedLoad())
}
