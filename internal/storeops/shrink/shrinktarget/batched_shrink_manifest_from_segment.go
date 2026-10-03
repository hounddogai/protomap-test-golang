package shrinktarget

import (
	markdownprofile "github.com/hounddogai/protomap-test-golang/internal/storeops/markdown/profile"
)

func SummarizePrimaryMarkdownSegmentsForManifest(items []*markdownprofile.PrimaryMarkdownSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveBatchedShrinkManifestsFromSegment(items []*markdownprofile.PrimaryMarkdownSegment) []*BatchedShrinkManifest {
	out := []*BatchedShrinkManifest{}
	for _, item := range items {
		derived := NewBatchedShrinkManifest(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceBatchedShrinkManifest(item *BatchedShrinkManifest) string {
	return markdownprofile.MarkdownSegmentBucket(item.NetTotal())
}
