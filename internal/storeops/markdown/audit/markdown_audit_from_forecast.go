package audit

import (
	handoverpreference "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/preference"
)

func SummarizeHandoverForecastsForAudit(items []*handoverpreference.HandoverForecast) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveMarkdownAuditsFromForecast(items []*handoverpreference.HandoverForecast) []*MarkdownAudit {
	out := []*MarkdownAudit{}
	for _, item := range items {
		derived := NewMarkdownAudit(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceMarkdownAudit(item *MarkdownAudit) string {
	return handoverpreference.NormalizeHandoverForecastCode(item.Code)
}
