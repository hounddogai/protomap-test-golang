package digest

import (
	attributionmilestone "github.com/hounddogai/protomap-test-golang/internal/insights/attribution/milestone"
)

func SummarizeAttributionMetricsForDigest(items []*attributionmilestone.AttributionMetric) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveFunnelDigestsFromMetric(items []*attributionmilestone.AttributionMetric) []*FunnelDigest {
	out := []*FunnelDigest{}
	for _, item := range items {
		derived := NewFunnelDigest(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeFunnelDigest(item *FunnelDigest) string {
	return attributionmilestone.NormalizeAttributionScoreCode(item.Code)
}
