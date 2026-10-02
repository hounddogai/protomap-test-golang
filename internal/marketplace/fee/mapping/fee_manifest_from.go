package mapping

import (
	buyboxclaim "github.com/hounddogai/protomap-test-golang/internal/marketplace/buybox/claim"
)

func SummarizeBuyBoxPoliciesForManifest(items []*buyboxclaim.BuyBoxPolicy) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveFeeManifestsFromPolicy(items []*buyboxclaim.BuyBoxPolicy) []*FeeManifest {
	out := []*FeeManifest{}
	for _, item := range items {
		derived := NewFeeManifest(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeFeeManifest(item *FeeManifest) string {
	return buyboxclaim.BatchedBuyBoxClaimBucket(item.EffectiveTotal())
}
