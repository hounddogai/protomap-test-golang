package lookbookcheckpoint

import (
	lookbookreview "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/review"
)

func SummarizeTieredLookbookThresholdsForClaim(items []*lookbookreview.TieredLookbookThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveLookbookClaimsFromThreshold(items []*lookbookreview.TieredLookbookThreshold) []*LookbookClaim {
	out := []*LookbookClaim{}
	for _, item := range items {
		derived := NewLookbookClaim(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ApplyLookbookClaim(item *LookbookClaim) string {
	return lookbookreview.TieredLookbookThresholdBucket(item.NetVolume())
}
