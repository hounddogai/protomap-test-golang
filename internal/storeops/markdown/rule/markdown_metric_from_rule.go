package rule

import (
	taskrule "github.com/hounddogai/protomap-test-golang/internal/storeops/task/rule"
)

func SummarizeGlobalTaskRulesForMetric(items []*taskrule.GlobalTaskRule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveMarkdownMetricsFromRule(items []*taskrule.GlobalTaskRule) []*MarkdownMetric {
	out := []*MarkdownMetric{}
	for _, item := range items {
		derived := NewMarkdownMetric(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeMarkdownMetric(item *MarkdownMetric) string {
	return taskrule.TaskEstimateBucket(item.ProjectedValue())
}
