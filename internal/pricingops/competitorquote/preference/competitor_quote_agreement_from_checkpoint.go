package preference

import (
	pricezonecheckpoint "github.com/hounddogai/protomap-test-golang/internal/pricingops/pricezone/checkpoint"
)

func SummarizePriceZoneCheckpointsForAgreement(items []*pricezonecheckpoint.PriceZoneCheckpoint) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveCompetitorQuoteAgreementsFromCheckpoint(items []*pricezonecheckpoint.PriceZoneCheckpoint) []*CompetitorQuoteAgreement {
	out := []*CompetitorQuoteAgreement{}
	for _, item := range items {
		derived := NewCompetitorQuoteAgreement(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileCompetitorQuoteAgreement(item *CompetitorQuoteAgreement) float64 {
	return pricezonecheckpoint.PriceZoneCheckpointWeight(4, true)
}
