package disputeplan

import (
	catalogfeedtemplate "github.com/hounddogai/protomap-test-golang/internal/vendorhub/catalogfeed/template"
)

func SummarizeCappedCatalogFeedTemplatesForMetric(items []*catalogfeedtemplate.CappedCatalogFeedTemplate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveDisputeMetricsFromTemplate(items []*catalogfeedtemplate.CappedCatalogFeedTemplate) []*DisputeMetric {
	out := []*DisputeMetric{}
	for _, item := range items {
		derived := NewDisputeMetric(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MatchDisputeMetric(item *DisputeMetric) float64 {
	return catalogfeedtemplate.CappedCatalogFeedTemplateWeight(3, true)
}
