package reserveledger

import (
	shipfromstorebundle "github.com/hounddogai/protomap-test-golang/internal/omnichannel/shipfromstore/bundle"
)

func SummarizeShipFromStoreEstimatesForMilestone(items []*shipfromstorebundle.ShipFromStoreEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveClickReserveMilestonesFromEstimate(items []*shipfromstorebundle.ShipFromStoreEstimate) []*ClickReserveMilestone {
	out := []*ClickReserveMilestone{}
	for _, item := range items {
		derived := NewClickReserveMilestone(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleClickReserveMilestone(item *ClickReserveMilestone) string {
	return shipfromstorebundle.ClassifyPendingShipFromStoreBundle(item.MeasuredValue())
}
