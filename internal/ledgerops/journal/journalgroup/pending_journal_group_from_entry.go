package journalgroup

import (
	journalcheckpoint "github.com/hounddogai/protomap-test-golang/internal/ledgerops/journal/checkpoint"
)

func SummarizeJournalEntriesForGroup(items []*journalcheckpoint.JournalEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DerivePendingJournalGroupsFromEntry(items []*journalcheckpoint.JournalEntry) []*PendingJournalGroup {
	out := []*PendingJournalGroup{}
	for _, item := range items {
		derived := NewPendingJournalGroup(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimatePendingJournalGroup(item *PendingJournalGroup) string {
	return journalcheckpoint.ClassifyJournalCheckpoint(item.WeightedLoad())
}
