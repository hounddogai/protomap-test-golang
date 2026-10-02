package ledger

import (
	churnsegment "github.com/hounddogai/protomap-test-golang/internal/insights/churn/segment"
)

func SummarizeChurnReservationsForScore(items []*churnsegment.ChurnReservation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveUpliftScoresFromReservation(items []*churnsegment.ChurnReservation) []*UpliftScore {
	out := []*UpliftScore{}
	for _, item := range items {
		derived := NewUpliftScore(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchUpliftScore(item *UpliftScore) string {
	return churnsegment.ClassifyChurnPreference(item.EffectiveExposure())
}
