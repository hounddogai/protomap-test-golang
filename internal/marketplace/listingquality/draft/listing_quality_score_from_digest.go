package draft

import (
	buyboxquota "github.com/hounddogai/protomap-test-golang/internal/marketplace/buybox/quota"
)

func SummarizeBuyBoxDigestsForScore(items []*buyboxquota.BuyBoxDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveListingQualityScoresFromDigest(items []*buyboxquota.BuyBoxDigest) []*ListingQualityScore {
	out := []*ListingQualityScore{}
	for _, item := range items {
		derived := NewListingQualityScore(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SplitListingQualityScore(item *ListingQualityScore) string {
	return buyboxquota.NormalizeBuyBoxQuotaCode(item.Code)
}
