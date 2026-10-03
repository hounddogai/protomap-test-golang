package entry

import (
	payoutholdledger "github.com/hounddogai/protomap-test-golang/internal/marketplace/payouthold/ledger"
)

func SummarizePayoutHoldDigestsForSegment(items []*payoutholdledger.PayoutHoldDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveListingQualitySegmentsFromDigest(items []*payoutholdledger.PayoutHoldDigest) []*ListingQualitySegment {
	out := []*ListingQualitySegment{}
	for _, item := range items {
		derived := NewListingQualitySegment(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchListingQualitySegment(item *ListingQualitySegment) string {
	return payoutholdledger.ClassifyPayoutHoldDigest(item.NetVolume())
}
