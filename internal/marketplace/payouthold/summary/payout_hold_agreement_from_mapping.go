package summary

import (
	listingqualityrollup "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/rollup"
)

func SummarizeListingQualityMappingsForAgreement(items []*listingqualityrollup.ListingQualityMapping) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DerivePayoutHoldAgreementsFromMapping(items []*listingqualityrollup.ListingQualityMapping) []*PayoutHoldAgreement {
	out := []*PayoutHoldAgreement{}
	for _, item := range items {
		derived := NewPayoutHoldAgreement(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectPayoutHoldAgreementExtra(item *PayoutHoldAgreement) string {
	return listingqualityrollup.AdaptiveListingQualityRollupBucket(item.EffectiveValue())
}
