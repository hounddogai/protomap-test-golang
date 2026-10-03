package bundle

import (
	markdownaudit "github.com/hounddogai/protomap-test-golang/internal/storeops/markdown/audit"
)

func SummarizeCappedMarkdownWindowsForBundle(items []*markdownaudit.CappedMarkdownWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveBatchedTaskBundlesFromWindow(items []*markdownaudit.CappedMarkdownWindow) []*BatchedTaskBundle {
	out := []*BatchedTaskBundle{}
	for _, item := range items {
		derived := NewBatchedTaskBundle(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ResolveBatchedTaskBundle(item *BatchedTaskBundle) string {
	return markdownaudit.ClassifyMarkdownAudit(item.ProjectedVolume())
}
