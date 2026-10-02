package reservation

import (
	journalgroup "github.com/hounddogai/protomap-test-golang/internal/ledgerops/journal/group"
)

func SummarizeJournalGroupsForReservation(items []*journalgroup.JournalGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveSettlementReservationsFromGroup(items []*journalgroup.JournalGroup) []*SettlementReservation {
	out := []*SettlementReservation{}
	for _, item := range items {
		derived := NewSettlementReservation(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeSettlementReservation(item *SettlementReservation) float64 {
	return journalgroup.JournalDraftWeight(8, true)
}
