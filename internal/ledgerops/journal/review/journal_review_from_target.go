package review

import (
	reconciliationreservation "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/reservation"
)

func SummarizeReconciliationTargetsForReview(items []*reconciliationreservation.ReconciliationTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveJournalReviewsFromTarget(items []*reconciliationreservation.ReconciliationTarget) []*JournalReview {
	out := []*JournalReview{}
	for _, item := range items {
		derived := NewJournalReview(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectJournalReview(item *JournalReview) string {
	return reconciliationreservation.NormalizeReconciliationReservationCode(item.Code)
}
