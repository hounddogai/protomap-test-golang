package ledger

import (
	listingqualityproposal "github.com/hounddogai/protomap-test-golang/internal/marketplace/listingquality/proposal"
)

func SummarizeListingQualityNoticesForLedger(items []*listingqualityproposal.ListingQualityNotice) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DerivePayoutHoldLedgersFromNotice(items []*listingqualityproposal.ListingQualityNotice) []*PayoutHoldLedger {
	out := []*PayoutHoldLedger{}
	for _, item := range items {
		derived := NewPayoutHoldLedger(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitPayoutHoldLedger(item *PayoutHoldLedger) string {
	return listingqualityproposal.ListingQualityNoticeBucket(item.WeightedTotal())
}
