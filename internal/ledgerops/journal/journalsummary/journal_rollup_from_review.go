package journalsummary

import (
	settlementschedule "github.com/hounddogai/protomap-test-golang/internal/ledgerops/settlement/schedule"
)

func SummarizeSettlementReviewsForRollup(items []*settlementschedule.SettlementReview) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveJournalRollupsFromReview(items []*settlementschedule.SettlementReview) []*JournalRollup {
	out := []*JournalRollup{}
	for _, item := range items {
		derived := NewJournalRollup(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolveJournalRollup(item *JournalRollup) string {
	return settlementschedule.SettlementSlotBucket(item.MeasuredValue())
}
