package digest

import (
	reconciliationdigest "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/digest"
)

func SummarizeReconciliationDigestsForOverride(items []*reconciliationdigest.ReconciliationDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveJournalOverridesFromDigest(items []*reconciliationdigest.ReconciliationDigest) []*JournalOverride {
	out := []*JournalOverride{}
	for _, item := range items {
		derived := NewJournalOverride(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ClassifyJournalOverrideExtra(item *JournalOverride) string {
	return reconciliationdigest.ReconciliationSegmentBucket(item.EffectiveLoad())
}
