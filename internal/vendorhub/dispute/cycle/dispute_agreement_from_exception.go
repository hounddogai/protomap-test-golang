package cycle

import (
	catalogfeedprofile "github.com/hounddogai/protomap-test-golang/internal/vendorhub/catalogfeed/profile"
)

func SummarizeCappedCatalogFeedExceptionsForAgreement(items []*catalogfeedprofile.CappedCatalogFeedException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveDisputeAgreementsFromException(items []*catalogfeedprofile.CappedCatalogFeedException) []*DisputeAgreement {
	out := []*DisputeAgreement{}
	for _, item := range items {
		derived := NewDisputeAgreement(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SummarizeDisputeAgreement(item *DisputeAgreement) float64 {
	return catalogfeedprofile.CappedCatalogFeedExceptionWeight(4, true)
}
