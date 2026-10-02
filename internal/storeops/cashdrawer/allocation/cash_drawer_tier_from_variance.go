package allocation

import (
	cashdrawermilestone "github.com/hounddogai/protomap-test-golang/internal/storeops/cashdrawer/milestone"
)

func SummarizeStrictCashDrawerVariancesForTier(items []*cashdrawermilestone.StrictCashDrawerVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveCashDrawerTiersFromVariance(items []*cashdrawermilestone.StrictCashDrawerVariance) []*CashDrawerTier {
	out := []*CashDrawerTier{}
	for _, item := range items {
		derived := NewCashDrawerTier(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateCashDrawerTier(item *CashDrawerTier) string {
	return cashdrawermilestone.ScheduledCashDrawerPreferenceBucket(item.EffectiveTotal())
}
