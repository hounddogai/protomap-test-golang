package rule

import (
	attributionmanifest "github.com/hounddogai/protomap-test-golang/internal/insights/attribution/manifest"
)

func SummarizeAttributionManifestsForPlan(items []*attributionmanifest.AttributionManifest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveGlobalFunnelPlansFromManifest(items []*attributionmanifest.AttributionManifest) []*GlobalFunnelPlan {
	out := []*GlobalFunnelPlan{}
	for _, item := range items {
		derived := NewGlobalFunnelPlan(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeGlobalFunnelPlan(item *GlobalFunnelPlan) string {
	return attributionmanifest.ClassifyAttributionManifest(item.MeasuredValue())
}
