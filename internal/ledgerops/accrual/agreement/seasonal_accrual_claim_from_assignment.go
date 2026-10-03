package agreement

import (
	journalbaseline "github.com/hounddogai/protomap-test-golang/internal/ledgerops/journal/baseline"
)

func SummarizeJournalAssignmentsForClaim(items []*journalbaseline.JournalAssignment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveSeasonalAccrualClaimsFromAssignment(items []*journalbaseline.JournalAssignment) []*SeasonalAccrualClaim {
	out := []*SeasonalAccrualClaim{}
	for _, item := range items {
		derived := NewSeasonalAccrualClaim(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SplitSeasonalAccrualClaim(item *SeasonalAccrualClaim) string {
	return journalbaseline.NormalizeJournalBaselineCode(item.Code)
}
