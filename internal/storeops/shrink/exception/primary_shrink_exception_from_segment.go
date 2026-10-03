package exception

import (
	markdownpolicy "github.com/hounddogai/protomap-test-golang/internal/storeops/markdown/policy"
)

func SummarizeWeightedMarkdownSegmentsForException(items []*markdownpolicy.WeightedMarkdownSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DerivePrimaryShrinkExceptionsFromSegment(items []*markdownpolicy.WeightedMarkdownSegment) []*PrimaryShrinkException {
	out := []*PrimaryShrinkException{}
	for _, item := range items {
		derived := NewPrimaryShrinkException(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankPrimaryShrinkException(item *PrimaryShrinkException) string {
	return markdownpolicy.ClassifyMarkdownPolicy(item.NetVolume())
}
