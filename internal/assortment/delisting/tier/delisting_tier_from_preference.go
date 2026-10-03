package tier

import (
	facingtemplate "github.com/hounddogai/protomap-test-golang/internal/assortment/facing/template"
)

func SummarizeFacingPreferencesForTier(items []*facingtemplate.FacingPreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveDelistingTiersFromPreference(items []*facingtemplate.FacingPreference) []*DelistingTier {
	out := []*DelistingTier{}
	for _, item := range items {
		derived := NewDelistingTier(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeDelistingTier(item *DelistingTier) string {
	return facingtemplate.FacingMilestoneBucket(item.ProjectedVolume())
}
