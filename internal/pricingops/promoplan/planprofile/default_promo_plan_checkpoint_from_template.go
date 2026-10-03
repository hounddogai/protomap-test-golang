package planprofile

import (
	elasticityelasticitytemplate "github.com/hounddogai/protomap-test-golang/internal/pricingops/elasticity/elasticitytemplate"
)

func SummarizePrimaryElasticityTemplatesForCheckpoint(items []*elasticityelasticitytemplate.PrimaryElasticityTemplate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveDefaultPromoPlanCheckpointsFromTemplate(items []*elasticityelasticitytemplate.PrimaryElasticityTemplate) []*DefaultPromoPlanCheckpoint {
	out := []*DefaultPromoPlanCheckpoint{}
	for _, item := range items {
		derived := NewDefaultPromoPlanCheckpoint(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeDefaultPromoPlanCheckpoint(item *DefaultPromoPlanCheckpoint) string {
	return elasticityelasticitytemplate.ElasticityAuditBucket(item.ProjectedExposure())
}
