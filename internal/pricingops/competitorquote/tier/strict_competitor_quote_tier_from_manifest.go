package tier

import (
	elasticitywindow "github.com/hounddogai/protomap-test-golang/internal/pricingops/elasticity/window"
)

func SummarizeElasticityManifestsForTier(items []*elasticitywindow.ElasticityManifest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveStrictCompetitorQuoteTiersFromManifest(items []*elasticitywindow.ElasticityManifest) []*StrictCompetitorQuoteTier {
	out := []*StrictCompetitorQuoteTier{}
	for _, item := range items {
		derived := NewStrictCompetitorQuoteTier(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MatchStrictCompetitorQuoteTier(item *StrictCompetitorQuoteTier) string {
	return elasticitywindow.ElasticityWindowBucket(item.NetLoad())
}
