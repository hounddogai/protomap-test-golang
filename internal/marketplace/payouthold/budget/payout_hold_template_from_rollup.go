package budget

import (
	listingqualityaudit "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/audit"
)

func SummarizeListingQualityRollupsForTemplate(items []*listingqualityaudit.ListingQualityRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DerivePayoutHoldTemplatesFromRollup(items []*listingqualityaudit.ListingQualityRollup) []*PayoutHoldTemplate {
	out := []*PayoutHoldTemplate{}
	for _, item := range items {
		derived := NewPayoutHoldTemplate(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func DerivePayoutHoldTemplate(item *PayoutHoldTemplate) float64 {
	return listingqualityaudit.ListingQualityAuditWeight(1, true)
}
