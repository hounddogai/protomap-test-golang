package checkpoint

import (
	clickreservereserveledger "github.com/hounddogai/protomap-test-golang/internal/omnichannel/clickreserve/reserveledger"
)

func SummarizeRegionalClickReserveLedgersForAudit(items []*clickreservereserveledger.RegionalClickReserveLedger) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveFallbackShipFromStoreAuditsFromLedger(items []*clickreservereserveledger.RegionalClickReserveLedger) []*FallbackShipFromStoreAudit {
	out := []*FallbackShipFromStoreAudit{}
	for _, item := range items {
		derived := NewFallbackShipFromStoreAudit(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeFallbackShipFromStoreAudit(item *FallbackShipFromStoreAudit) float64 {
	return clickreservereserveledger.RegionalClickReserveLedgerWeight(2, true)
}
