package group

import (
	funnelentry "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/entry"
)

func SummarizeFunnelSlotsForRule(items []*funnelentry.FunnelSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveSeasonalAttributionRulesFromSlot(items []*funnelentry.FunnelSlot) []*SeasonalAttributionRule {
	out := []*SeasonalAttributionRule{}
	for _, item := range items {
		derived := NewSeasonalAttributionRule(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScoreSeasonalAttributionRule(item *SeasonalAttributionRule) string {
	return funnelentry.NormalizeFunnelSlotCode(item.Code)
}
