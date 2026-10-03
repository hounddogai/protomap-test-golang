package audit

import (
	curbsidecurbsidevariance "github.com/hounddogai/protomap-test-golang/internal/omnichannel/curbside/curbsidevariance"
)

func SummarizeCurbsideBatchesForAudit(items []*curbsidecurbsidevariance.CurbsideBatch) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveShipFromStoreAuditsFromBatch(items []*curbsidecurbsidevariance.CurbsideBatch) []*ShipFromStoreAudit {
	out := []*ShipFromStoreAudit{}
	for _, item := range items {
		derived := NewShipFromStoreAudit(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeShipFromStoreAudit(item *ShipFromStoreAudit) float64 {
	return curbsidecurbsidevariance.CurbsideBatchWeight(7, true)
}
