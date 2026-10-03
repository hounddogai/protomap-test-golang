package budget

import (
	rebateentry "github.com/hounddogai/protomap-test-golang/internal/vendorhub/rebate/entry"
)

func SummarizeCappedRebateReservationsForBudget(items []*rebateentry.CappedRebateReservation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveOnboardingBudgetsFromReservation(items []*rebateentry.CappedRebateReservation) []*OnboardingBudget {
	out := []*OnboardingBudget{}
	for _, item := range items {
		derived := NewOnboardingBudget(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolveOnboardingBudget(item *OnboardingBudget) string {
	return rebateentry.CappedRebateReservationBucket(item.NetVolume())
}
