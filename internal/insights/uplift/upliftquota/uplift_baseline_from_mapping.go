package upliftquota

import (
	funneloverrideitem "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/overrideitem"
)

func SummarizeFunnelMappingsForBaseline(items []*funneloverrideitem.FunnelMapping) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveUpliftBaselinesFromMapping(items []*funneloverrideitem.FunnelMapping) []*UpliftBaseline {
	out := []*UpliftBaseline{}
	for _, item := range items {
		derived := NewUpliftBaseline(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveUpliftBaseline(item *UpliftBaseline) string {
	return funneloverrideitem.FunnelOverrideBucket(item.NetVolume())
}
