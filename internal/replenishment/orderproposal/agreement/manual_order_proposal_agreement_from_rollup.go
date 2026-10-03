package agreement

import (
	forecastrunallocation "github.com/hounddogai/protomap-test-golang/internal/replenishment/forecastrun/allocation"
)

func SummarizeSeasonalForecastRunRollupsForAgreement(items []*forecastrunallocation.SeasonalForecastRunRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveManualOrderProposalAgreementsFromRollup(items []*forecastrunallocation.SeasonalForecastRunRollup) []*ManualOrderProposalAgreement {
	out := []*ManualOrderProposalAgreement{}
	for _, item := range items {
		derived := NewManualOrderProposalAgreement(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SummarizeManualOrderProposalAgreement(item *ManualOrderProposalAgreement) string {
	return forecastrunallocation.NormalizeSeasonalForecastRunRollupCode(item.Code)
}
