package tier

import (
	outreachmetric "github.com/hounddogai/protomap-test-golang/internal/clienteling/outreach/metric"
)

func SummarizeFallbackOutreachAdjustmentsForTier(items []*outreachmetric.FallbackOutreachAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveLookbookTiersFromAdjustment(items []*outreachmetric.FallbackOutreachAdjustment) []*LookbookTier {
	out := []*LookbookTier{}
	for _, item := range items {
		derived := NewLookbookTier(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateLookbookTier(item *LookbookTier) string {
	return outreachmetric.OutreachManifestBucket(item.NetValue())
}
