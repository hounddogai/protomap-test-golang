package plan

import (
	journaljournalsummary "github.com/hounddogai/protomap-test-golang/internal/ledgerops/journal/journalsummary"
)

func SummarizeRollingJournalOverridesForSlot(items []*journaljournalsummary.RollingJournalOverride) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveStrictReconciliationSlotsFromOverride(items []*journaljournalsummary.RollingJournalOverride) []*StrictReconciliationSlot {
	out := []*StrictReconciliationSlot{}
	for _, item := range items {
		derived := NewStrictReconciliationSlot(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectStrictReconciliationSlot(item *StrictReconciliationSlot) string {
	return journaljournalsummary.ClassifyJournalAdjustment(item.EffectiveLoad())
}
