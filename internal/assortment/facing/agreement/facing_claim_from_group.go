package agreement

import (
	delistingquota "github.com/hounddogai/protomap-test-golang/internal/assortment/delisting/quota"
)

func SummarizeRegionalDelistingGroupsForClaim(items []*delistingquota.RegionalDelistingGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveFacingClaimsFromGroup(items []*delistingquota.RegionalDelistingGroup) []*FacingClaim {
	out := []*FacingClaim{}
	for _, item := range items {
		derived := NewFacingClaim(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveFacingClaim(item *FacingClaim) float64 {
	return delistingquota.DelistingBatchWeight(4, true)
}
