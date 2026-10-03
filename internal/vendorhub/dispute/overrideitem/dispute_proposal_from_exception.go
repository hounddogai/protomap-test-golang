package overrideitem

import (
	catalogfeedreview "github.com/hounddogai/protomap-test-golang/internal/vendorhub/catalogfeed/review"
)

func SummarizeCatalogFeedExceptionsForProposal(items []*catalogfeedreview.CatalogFeedException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveDisputeProposalsFromException(items []*catalogfeedreview.CatalogFeedException) []*DisputeProposal {
	out := []*DisputeProposal{}
	for _, item := range items {
		derived := NewDisputeProposal(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateDisputeProposal(item *DisputeProposal) float64 {
	return catalogfeedreview.CatalogFeedReviewWeight(5, true)
}
