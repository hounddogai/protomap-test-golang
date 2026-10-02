package elasticitytemplate

import (
	elasticitytemplate "github.com/hounddogai/protomap-test-golang/internal/pricingops/elasticity/template"
)

func SummarizeManualElasticityNoticesForPreference(items []*elasticitytemplate.ManualElasticityNotice) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveElasticityPreferencesFromNotice(items []*elasticitytemplate.ManualElasticityNotice) []*ElasticityPreference {
	out := []*ElasticityPreference{}
	for _, item := range items {
		derived := NewElasticityPreference(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveElasticityPreference(item *ElasticityPreference) string {
	return elasticitytemplate.ManualElasticityNoticeBucket(item.ProjectedValue())
}
