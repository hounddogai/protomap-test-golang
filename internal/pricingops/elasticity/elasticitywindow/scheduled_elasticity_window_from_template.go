package elasticitywindow

import (
	pricezonetemplate "github.com/hounddogai/protomap-test-golang/internal/pricingops/pricezone/template"
)

func SummarizePriceZoneTemplatesForWindow(items []*pricezonetemplate.PriceZoneTemplate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveScheduledElasticityWindowsFromTemplate(items []*pricezonetemplate.PriceZoneTemplate) []*ScheduledElasticityWindow {
	out := []*ScheduledElasticityWindow{}
	for _, item := range items {
		derived := NewScheduledElasticityWindow(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeScheduledElasticityWindow(item *ScheduledElasticityWindow) float64 {
	return pricezonetemplate.PriceZoneBaselineWeight(8, true)
}
