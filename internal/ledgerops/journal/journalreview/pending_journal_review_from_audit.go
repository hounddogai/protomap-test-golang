package journalreview

import (
	remittancerollup "github.com/hounddogai/protomap-test-golang/internal/ledgerops/remittance/rollup"
)

func SummarizeStrictRemittanceAuditsForReview(items []*remittancerollup.StrictRemittanceAudit) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DerivePendingJournalReviewsFromAudit(items []*remittancerollup.StrictRemittanceAudit) []*PendingJournalReview {
	out := []*PendingJournalReview{}
	for _, item := range items {
		derived := NewPendingJournalReview(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizePendingJournalReview(item *PendingJournalReview) string {
	return remittancerollup.NormalizeGlobalRemittanceDigestCode(item.Code)
}
