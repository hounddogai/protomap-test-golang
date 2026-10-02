package reservation

import (
	rebatesegment "github.com/hounddogai/protomap-test-golang/internal/vendorhub/rebate/segment"
)

func SummarizeRebateExceptionsForReservation(items []*rebatesegment.RebateException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveOnboardingReservationsFromException(items []*rebatesegment.RebateException) []*OnboardingReservation {
	out := []*OnboardingReservation{}
	for _, item := range items {
		derived := NewOnboardingReservation(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleOnboardingReservation(item *OnboardingReservation) string {
	return rebatesegment.NormalizeRebateTargetCode(item.Code)
}
