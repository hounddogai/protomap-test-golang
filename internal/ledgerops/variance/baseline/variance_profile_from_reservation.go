package baseline

import (
	journalreservation "github.com/hounddogai/protomap-test-golang/internal/ledgerops/journal/reservation"
)

func SummarizeJournalReservationsForProfile(items []*journalreservation.JournalReservation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveVarianceProfilesFromReservation(items []*journalreservation.JournalReservation) []*VarianceProfile {
	out := []*VarianceProfile{}
	for _, item := range items {
		derived := NewVarianceProfile(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeVarianceProfile(item *VarianceProfile) string {
	return journalreservation.ClassifyJournalReservation(item.ProjectedValue())
}
