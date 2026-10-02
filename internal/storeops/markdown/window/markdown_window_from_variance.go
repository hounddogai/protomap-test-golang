package window

import (
	markdownvariance "github.com/hounddogai/protomap-test-golang/internal/storeops/markdown/variance"
)

func SummarizeMarkdownVariancesForWindow(items []*markdownvariance.MarkdownVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveMarkdownWindowsFromVariance(items []*markdownvariance.MarkdownVariance) []*MarkdownWindow {
	out := []*MarkdownWindow{}
	for _, item := range items {
		derived := NewMarkdownWindow(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileMarkdownWindow(item *MarkdownWindow) string {
	return markdownvariance.NormalizeMarkdownVarianceCode(item.Code)
}
