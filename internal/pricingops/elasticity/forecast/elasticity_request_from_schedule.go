package forecast

import (
	priceladdersnapshot "github.com/hounddogai/protomap-test-golang/internal/pricingops/priceladder/snapshot"
)

func SummarizePriceLadderSchedulesForRequest(items []*priceladdersnapshot.PriceLadderSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveElasticityRequestsFromSchedule(items []*priceladdersnapshot.PriceLadderSchedule) []*ElasticityRequest {
	out := []*ElasticityRequest{}
	for _, item := range items {
		derived := NewElasticityRequest(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeElasticityRequest(item *ElasticityRequest) string {
	return priceladdersnapshot.PriceLadderAuditBucket(item.AdjustedValue())
}
