package window

import (
	competitorquotepreference "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/preference"
)

func SummarizeCompetitorQuoteReservationsForManifest(items []*competitorquotepreference.CompetitorQuoteReservation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveElasticityManifestsFromReservation(items []*competitorquotepreference.CompetitorQuoteReservation) []*ElasticityManifest {
	out := []*ElasticityManifest{}
	for _, item := range items {
		derived := NewElasticityManifest(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileElasticityManifest(item *ElasticityManifest) string {
	return competitorquotepreference.ClassifyCompetitorQuoteException(item.ProjectedVolume())
}
