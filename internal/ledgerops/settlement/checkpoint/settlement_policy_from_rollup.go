package checkpoint

import (
	journaljournalsummary "github.com/hounddogai/protomap-test-golang/internal/ledgerops/journal/journalsummary"
)

func SummarizeJournalRollupsForPolicy(items []*journaljournalsummary.JournalRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveSettlementPoliciesFromRollup(items []*journaljournalsummary.JournalRollup) []*SettlementPolicy {
	out := []*SettlementPolicy{}
	for _, item := range items {
		derived := NewSettlementPolicy(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ApplySettlementPolicy(item *SettlementPolicy) string {
	return journaljournalsummary.ClassifyJournalAdjustment(item.ProjectedExposure())
}
