package segment

import (
	churnchurndraft "github.com/hounddogai/protomap-test-golang/internal/insights/churn/churndraft"
)

func SummarizeChurnPoliciesForReservation(items []*churnchurndraft.ChurnPolicy) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveChurnReservationsFromPolicy(items []*churnchurndraft.ChurnPolicy) []*ChurnReservation {
	out := []*ChurnReservation{}
	for _, item := range items {
		derived := NewChurnReservation(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeChurnReservation(item *ChurnReservation) float64 {
	return churnchurndraft.ChurnPolicyWeight(6, true)
}
