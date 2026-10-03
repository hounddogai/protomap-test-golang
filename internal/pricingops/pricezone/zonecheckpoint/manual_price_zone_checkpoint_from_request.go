package zonecheckpoint

import (
	clearancerequest "github.com/hounddogai/protomap-test-golang/internal/pricingops/clearance/request"
)

func SummarizeClearanceRequestsForCheckpoint(items []*clearancerequest.ClearanceRequest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveManualPriceZoneCheckpointsFromRequest(items []*clearancerequest.ClearanceRequest) []*ManualPriceZoneCheckpoint {
	out := []*ManualPriceZoneCheckpoint{}
	for _, item := range items {
		derived := NewManualPriceZoneCheckpoint(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileManualPriceZoneCheckpoint(item *ManualPriceZoneCheckpoint) string {
	return clearancerequest.ClearanceThresholdBucket(item.ProjectedExposure())
}
