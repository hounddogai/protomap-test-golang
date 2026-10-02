package manifest

import (
	journalexception "github.com/hounddogai/protomap-test-golang/internal/ledgerops/journal/exception"
)

func SummarizeAdaptiveJournalExceptionsForAdjustment(items []*journalexception.AdaptiveJournalException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveWeightedAccrualAdjustmentsFromException(items []*journalexception.AdaptiveJournalException) []*WeightedAccrualAdjustment {
	out := []*WeightedAccrualAdjustment{}
	for _, item := range items {
		derived := NewWeightedAccrualAdjustment(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleWeightedAccrualAdjustment(item *WeightedAccrualAdjustment) string {
	return journalexception.ClassifyBatchedJournalGroup(item.WeightedVolume())
}
