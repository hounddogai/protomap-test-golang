package churncheckpoint

import (
	uplifttemplate "github.com/hounddogai/protomap-test-golang/internal/insights/uplift/template"
)

func SummarizeUpliftTemplatesForCheckpoint(items []*uplifttemplate.UpliftTemplate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveFallbackChurnCheckpointsFromTemplate(items []*uplifttemplate.UpliftTemplate) []*FallbackChurnCheckpoint {
	out := []*FallbackChurnCheckpoint{}
	for _, item := range items {
		derived := NewFallbackChurnCheckpoint(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func RankFallbackChurnCheckpoint(item *FallbackChurnCheckpoint) string {
	return uplifttemplate.ClassifyStrictUpliftRule(item.WeightedLoad())
}
