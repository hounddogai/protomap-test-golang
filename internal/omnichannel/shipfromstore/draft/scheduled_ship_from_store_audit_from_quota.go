package draft

import (
	clickreservetier "github.com/hounddogai/protomap-test-golang/internal/omnichannel/clickreserve/tier"
)

func SummarizeClickReserveQuotasForAudit(items []*clickreservetier.ClickReserveQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveScheduledShipFromStoreAuditsFromQuota(items []*clickreservetier.ClickReserveQuota) []*ScheduledShipFromStoreAudit {
	out := []*ScheduledShipFromStoreAudit{}
	for _, item := range items {
		derived := NewScheduledShipFromStoreAudit(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SummarizeScheduledShipFromStoreAudit(item *ScheduledShipFromStoreAudit) string {
	return clickreservetier.GlobalClickReserveReservationBucket(item.MeasuredValue())
}
