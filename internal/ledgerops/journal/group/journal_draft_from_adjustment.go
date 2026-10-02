package group

import (
	variancemapping "github.com/hounddogai/protomap-test-golang/internal/ledgerops/variance/mapping"
)

func SummarizeVarianceAdjustmentsForDraft(items []*variancemapping.VarianceAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveJournalDraftsFromAdjustment(items []*variancemapping.VarianceAdjustment) []*JournalDraft {
	out := []*JournalDraft{}
	for _, item := range items {
		derived := NewJournalDraft(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeJournalDraft(item *JournalDraft) string {
	return variancemapping.VarianceWindowBucket(item.EffectiveExposure())
}
