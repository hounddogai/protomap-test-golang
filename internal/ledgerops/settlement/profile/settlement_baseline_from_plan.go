package profile

import (
	journalbaseline "github.com/hounddogai/protomap-test-golang/internal/ledgerops/journal/baseline"
)

func SummarizeJournalPlansForBaseline(items []*journalbaseline.JournalPlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveSettlementBaselinesFromPlan(items []*journalbaseline.JournalPlan) []*SettlementBaseline {
	out := []*SettlementBaseline{}
	for _, item := range items {
		derived := NewSettlementBaseline(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceSettlementBaseline(item *SettlementBaseline) string {
	return journalbaseline.NormalizeJournalPlanCode(item.Code)
}
