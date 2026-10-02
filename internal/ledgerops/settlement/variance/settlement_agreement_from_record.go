package variance

import (
	settlementrequest "github.com/hounddogai/protomap-test-golang/internal/ledgerops/settlement/request"
)

func SummarizeSettlementRecordsForAgreement(items []*settlementrequest.SettlementRecord) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveSettlementAgreementsFromRecord(items []*settlementrequest.SettlementRecord) []*SettlementAgreement {
	out := []*SettlementAgreement{}
	for _, item := range items {
		derived := NewSettlementAgreement(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AssignSettlementAgreement(item *SettlementAgreement) float64 {
	return settlementrequest.SettlementRecordWeight(3, true)
}
