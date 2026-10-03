package score

import (
	elasticitywindow "github.com/hounddogai/protomap-test-golang/internal/pricingops/elasticity/window"
)

func SummarizeElasticityManifestsForScore(items []*elasticitywindow.ElasticityManifest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveManualPromoPlanScoresFromManifest(items []*elasticitywindow.ElasticityManifest) []*ManualPromoPlanScore {
	out := []*ManualPromoPlanScore{}
	for _, item := range items {
		derived := NewManualPromoPlanScore(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AssignManualPromoPlanScore(item *ManualPromoPlanScore) string {
	return elasticitywindow.NormalizeElasticityManifestCode(item.Code)
}
