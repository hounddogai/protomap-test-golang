package variancebaseline

import (
	accrualbundle "github.com/hounddogai/protomap-test-golang/internal/ledgerops/accrual/bundle"
)

func SummarizeAccrualEntriesForAdjustment(items []*accrualbundle.AccrualEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveSeasonalVarianceAdjustmentsFromEntry(items []*accrualbundle.AccrualEntry) []*SeasonalVarianceAdjustment {
	out := []*SeasonalVarianceAdjustment{}
	for _, item := range items {
		derived := NewSeasonalVarianceAdjustment(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankSeasonalVarianceAdjustment(item *SeasonalVarianceAdjustment) float64 {
	return accrualbundle.AccrualEntryWeight(1, true)
}
