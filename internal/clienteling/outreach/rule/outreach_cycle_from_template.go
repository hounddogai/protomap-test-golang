package rule

import (
	outreachscore "github.com/hounddogai/protomap-test-golang/internal/clienteling/outreach/score"
)

func SummarizeOutreachTemplatesForCycle(items []*outreachscore.OutreachTemplate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveOutreachCyclesFromTemplate(items []*outreachscore.OutreachTemplate) []*OutreachCycle {
	out := []*OutreachCycle{}
	for _, item := range items {
		derived := NewOutreachCycle(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ClassifyOutreachCycleExtra(item *OutreachCycle) string {
	return outreachscore.ClassifyLegacyOutreachScore(item.WeightedTotal())
}
