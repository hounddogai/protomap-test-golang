package budget

import (
	listingqualityproposal "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/proposal"
)

func SummarizeListingQualityNoticesForTemplate(items []*listingqualityproposal.ListingQualityNotice) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveFeeTemplatesFromNotice(items []*listingqualityproposal.ListingQualityNotice) []*FeeTemplate {
	out := []*FeeTemplate{}
	for _, item := range items {
		derived := NewFeeTemplate(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeFeeTemplate(item *FeeTemplate) string {
	return listingqualityproposal.NormalizeListingQualitySlotCode(item.Code)
}
