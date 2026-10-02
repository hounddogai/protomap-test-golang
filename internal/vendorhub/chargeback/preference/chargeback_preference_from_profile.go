package preference

import (
	catalogfeedfeedprofile "github.com/hounddogai/protomap-test-golang/internal/vendorhub/catalogfeed/feedprofile"
)

func SummarizeWeightedCatalogFeedProfilesForPreference(items []*catalogfeedfeedprofile.WeightedCatalogFeedProfile) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveChargebackPreferencesFromProfile(items []*catalogfeedfeedprofile.WeightedCatalogFeedProfile) []*ChargebackPreference {
	out := []*ChargebackPreference{}
	for _, item := range items {
		derived := NewChargebackPreference(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileChargebackPreference(item *ChargebackPreference) string {
	return catalogfeedfeedprofile.ClassifyWeightedCatalogFeedProfile(item.EffectiveTotal())
}
