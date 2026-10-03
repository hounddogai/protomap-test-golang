package window

import (
	remittanceforecast "github.com/hounddogai/protomap-test-golang/internal/ledgerops/remittance/forecast"
)

func SummarizeFallbackRemittanceTiersForMetric(items []*remittanceforecast.FallbackRemittanceTier) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveLegacySettlementMetricsFromTier(items []*remittanceforecast.FallbackRemittanceTier) []*LegacySettlementMetric {
	out := []*LegacySettlementMetric{}
	for _, item := range items {
		derived := NewLegacySettlementMetric(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectLegacySettlementMetric(item *LegacySettlementMetric) string {
	return remittanceforecast.FallbackRemittanceTierBucket(item.MeasuredValue())
}
