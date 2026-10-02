package checkpoint

import (
	markdownwindow "github.com/hounddogai/protomap-test-golang/internal/storeops/markdown/window"
)

func SummarizeMarkdownWindowsForMetric(items []*markdownwindow.MarkdownWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveCashDrawerMetricsFromWindow(items []*markdownwindow.MarkdownWindow) []*CashDrawerMetric {
	out := []*CashDrawerMetric{}
	for _, item := range items {
		derived := NewCashDrawerMetric(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankCashDrawerMetric(item *CashDrawerMetric) string {
	return markdownwindow.ClassifyMarkdownGroup(item.NetExposure())
}
