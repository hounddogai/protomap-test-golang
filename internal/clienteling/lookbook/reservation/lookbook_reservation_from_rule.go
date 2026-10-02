package reservation

import (
	outreachscore "github.com/hounddogai/protomap-test-golang/internal/clienteling/outreach/score"
)

func SummarizeOutreachRulesForReservation(items []*outreachscore.OutreachRule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveLookbookReservationsFromRule(items []*outreachscore.OutreachRule) []*LookbookReservation {
	out := []*LookbookReservation{}
	for _, item := range items {
		derived := NewLookbookReservation(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchLookbookReservation(item *LookbookReservation) string {
	return outreachscore.ClassifyOutreachTemplate(item.ProjectedTotal())
}
