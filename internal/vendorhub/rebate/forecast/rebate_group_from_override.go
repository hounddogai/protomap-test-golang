package forecast

import (
	catalogfeedfeedprofile "github.com/hounddogai/protomap-test-golang/internal/vendorhub/catalogfeed/feedprofile"
)

func SummarizeRollingCatalogFeedOverridesForGroup(items []*catalogfeedfeedprofile.RollingCatalogFeedOverride) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveRebateGroupsFromOverride(items []*catalogfeedfeedprofile.RollingCatalogFeedOverride) []*RebateGroup {
	out := []*RebateGroup{}
	for _, item := range items {
		derived := NewRebateGroup(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankRebateGroup(item *RebateGroup) string {
	return catalogfeedfeedprofile.ClassifyWeightedCatalogFeedProfile(item.EffectiveExposure())
}
