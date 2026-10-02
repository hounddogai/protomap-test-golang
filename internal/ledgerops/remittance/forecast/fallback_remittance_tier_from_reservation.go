package forecast

import (
	settlementreservation "github.com/hounddogai/protomap-test-golang/internal/ledgerops/settlement/reservation"
)

func SummarizeSettlementReservationsForTier(items []*settlementreservation.SettlementReservation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveFallbackRemittanceTiersFromReservation(items []*settlementreservation.SettlementReservation) []*FallbackRemittanceTier {
	out := []*FallbackRemittanceTier{}
	for _, item := range items {
		derived := NewFallbackRemittanceTier(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeFallbackRemittanceTier(item *FallbackRemittanceTier) float64 {
	return settlementreservation.SettlementSummaryWeight(5, true)
}
