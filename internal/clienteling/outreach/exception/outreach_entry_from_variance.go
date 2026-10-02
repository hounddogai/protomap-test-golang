package exception

import (
	stylistvariance "github.com/hounddogai/protomap-test-golang/internal/clienteling/stylist/variance"
)

func SummarizeStylistVariancesForEntry(items []*stylistvariance.StylistVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveOutreachEntriesFromVariance(items []*stylistvariance.StylistVariance) []*OutreachEntry {
	out := []*OutreachEntry{}
	for _, item := range items {
		derived := NewOutreachEntry(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeOutreachEntryExtra(item *OutreachEntry) string {
	return stylistvariance.SeasonalStylistForecastBucket(item.MeasuredValue())
}
