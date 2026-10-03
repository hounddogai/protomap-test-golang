package snapshot

import (
	safetystockquota "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/quota"
)

func SummarizeSafetyStockQuotasForReservation(items []*safetystockquota.SafetyStockQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveTieredTransferReservationsFromQuota(items []*safetystockquota.SafetyStockQuota) []*TieredTransferReservation {
	out := []*TieredTransferReservation{}
	for _, item := range items {
		derived := NewTieredTransferReservation(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeTieredTransferReservation(item *TieredTransferReservation) string {
	return safetystockquota.NormalizeSafetyStockMappingCode(item.Code)
}
