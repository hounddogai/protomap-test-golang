package snapshot

import (
	variancerequest "github.com/hounddogai/protomap-test-golang/internal/ledgerops/variance/request"
)

func SummarizeVarianceRequestsForRecord(items []*variancerequest.VarianceRequest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveScheduledVarianceRecordsFromRequest(items []*variancerequest.VarianceRequest) []*ScheduledVarianceRecord {
	out := []*ScheduledVarianceRecord{}
	for _, item := range items {
		derived := NewScheduledVarianceRecord(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankScheduledVarianceRecord(item *ScheduledVarianceRecord) string {
	return variancerequest.NormalizeVarianceRequestCode(item.Code)
}
