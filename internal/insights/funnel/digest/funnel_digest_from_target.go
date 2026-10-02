package digest

import (
	basketbasketdigest "github.com/hounddogai/protomap-test-golang/internal/insights/basket/basketdigest"
)

func SummarizeDefaultBasketTargetsForDigest(items []*basketbasketdigest.DefaultBasketTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveFunnelDigestsFromTarget(items []*basketbasketdigest.DefaultBasketTarget) []*FunnelDigest {
	out := []*FunnelDigest{}
	for _, item := range items {
		derived := NewFunnelDigest(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeFunnelDigest(item *FunnelDigest) string {
	return basketbasketdigest.NormalizeBasketAgreementCode(item.Code)
}
