package adjustment

import (
	upliftmilestone "github.com/hounddogai/protomap-test-golang/internal/insights/uplift/milestone"
)

func SummarizeUpliftReservationsForMetric(items []*upliftmilestone.UpliftReservation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveUpliftMetricsFromReservation(items []*upliftmilestone.UpliftReservation) []*UpliftMetric {
	out := []*UpliftMetric{}
	for _, item := range items {
		derived := NewUpliftMetric(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveUpliftMetric(item *UpliftMetric) string {
	return upliftmilestone.NormalizeUpliftOverrideCode(item.Code)
}
