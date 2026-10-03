package variance

import (
	accrualdraft "github.com/hounddogai/protomap-test-golang/internal/ledgerops/accrual/draft"
)

func SummarizeAccrualAgreementsForAgreement(items []*accrualdraft.AccrualAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveSettlementAgreementsFromAgreement(items []*accrualdraft.AccrualAgreement) []*SettlementAgreement {
	out := []*SettlementAgreement{}
	for _, item := range items {
		derived := NewSettlementAgreement(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleSettlementAgreement(item *SettlementAgreement) string {
	return accrualdraft.NormalizeAccrualAgreementCode(item.Code)
}
