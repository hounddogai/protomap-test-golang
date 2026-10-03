package claim

import (
	journaljournalgroup "github.com/hounddogai/protomap-test-golang/internal/ledgerops/journal/journalgroup"
)

func SummarizePendingJournalGroupsForClaim(items []*journaljournalgroup.PendingJournalGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveScheduledAccrualClaimsFromGroup(items []*journaljournalgroup.PendingJournalGroup) []*ScheduledAccrualClaim {
	out := []*ScheduledAccrualClaim{}
	for _, item := range items {
		derived := NewScheduledAccrualClaim(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}
