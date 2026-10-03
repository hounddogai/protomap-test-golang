package summary

import (
	settlementreservation "github.com/hounddogai/protomap-test-golang/internal/ledgerops/settlement/reservation"
)

func SummarizeSettlementReservationsForManifest(items []*settlementreservation.SettlementReservation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveJournalManifestsFromReservation(items []*settlementreservation.SettlementReservation) []*JournalManifest {
	out := []*JournalManifest{}
	for _, item := range items {
		derived := NewJournalManifest(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchJournalManifest(item *JournalManifest) string {
	return settlementreservation.SettlementTemplateBucket(item.EffectiveVolume())
}
