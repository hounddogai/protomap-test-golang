package cohortadjustment

import (
	upliftupliftquota "github.com/hounddogai/protomap-test-golang/internal/insights/uplift/upliftquota"
)

func SummarizeUpliftBaselinesForVariance(items []*upliftupliftquota.UpliftBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveRegionalCohortVariancesFromBaseline(items []*upliftupliftquota.UpliftBaseline) []*RegionalCohortVariance {
	out := []*RegionalCohortVariance{}
	for _, item := range items {
		derived := NewRegionalCohortVariance(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateRegionalCohortVariance(item *RegionalCohortVariance) string {
	return upliftupliftquota.TieredUpliftQuotaBucket(item.MeasuredValue())
}
