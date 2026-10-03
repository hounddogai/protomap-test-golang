package tier

import (
	journalreview "github.com/hounddogai/protomap-test-golang/internal/ledgerops/journal/review"
)

func SummarizeJournalReviewsForTier(items []*journalreview.JournalReview) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveReconciliationTiersFromReview(items []*journalreview.JournalReview) []*ReconciliationTier {
	out := []*ReconciliationTier{}
	for _, item := range items {
		derived := NewReconciliationTier(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateReconciliationTier(item *ReconciliationTier) string {
	return journalreview.ClassifyJournalReview(item.WeightedVolume())
}
