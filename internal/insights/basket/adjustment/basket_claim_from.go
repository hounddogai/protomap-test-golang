package adjustment

import (
	attributionmanifest "github.com/hounddogai/protomap-test-golang/internal/insights/attribution/manifest"
)

func SummarizeAttributionPoliciesForClaim(items []*attributionmanifest.AttributionPolicy) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveBasketClaimsFromPolicy(items []*attributionmanifest.AttributionPolicy) []*BasketClaim {
	out := []*BasketClaim{}
	for _, item := range items {
		derived := NewBasketClaim(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeBasketClaim(item *BasketClaim) string {
	return attributionmanifest.ClassifyAdaptiveAttributionSnapshot(item.AdjustedTotal())
}
