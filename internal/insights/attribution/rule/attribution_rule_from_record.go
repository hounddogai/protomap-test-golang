package rule

import (
	funnelrecorditem "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/recorditem"
)

func SummarizeFunnelRecordsForRule(items []*funnelrecorditem.FunnelRecord) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveAttributionRulesFromRecord(items []*funnelrecorditem.FunnelRecord) []*AttributionRule {
	out := []*AttributionRule{}
	for _, item := range items {
		derived := NewAttributionRule(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ResolveAttributionRule(item *AttributionRule) float64 {
	return funnelrecorditem.FunnelRecordWeight(4, true)
}
