package threshold

import (
	markdownestimate "github.com/hounddogai/protomap-test-golang/internal/storeops/markdown/estimate"
)

func SummarizeRollingMarkdownAuditsForMetric(items []*markdownestimate.RollingMarkdownAudit) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveShrinkMetricsFromAudit(items []*markdownestimate.RollingMarkdownAudit) []*ShrinkMetric {
	out := []*ShrinkMetric{}
	for _, item := range items {
		derived := NewShrinkMetric(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileShrinkMetric(item *ShrinkMetric) string {
	return markdownestimate.NormalizeMarkdownEntryCode(item.Code)
}
