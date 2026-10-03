package assignment

import (
	catalogfeedagreement "github.com/hounddogai/protomap-test-golang/internal/vendorhub/catalogfeed/agreement"
)

func SummarizeLenientCatalogFeedDraftsForEstimate(items []*catalogfeedagreement.LenientCatalogFeedDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveDisputeEstimatesFromDraft(items []*catalogfeedagreement.LenientCatalogFeedDraft) []*DisputeEstimate {
	out := []*DisputeEstimate{}
	for _, item := range items {
		derived := NewDisputeEstimate(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateDisputeEstimate(item *DisputeEstimate) string {
	return catalogfeedagreement.NormalizeLenientCatalogFeedDraftCode(item.Code)
}
