package ledger

import (
	chargebacktemplate "github.com/hounddogai/protomap-test-golang/internal/vendorhub/chargeback/template"
)

func SummarizeChargebackNoticesForLedger(items []*chargebacktemplate.ChargebackNotice) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveDisputeLedgersFromNotice(items []*chargebacktemplate.ChargebackNotice) []*DisputeLedger {
	out := []*DisputeLedger{}
	for _, item := range items {
		derived := NewDisputeLedger(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyDisputeLedgerExtra(item *DisputeLedger) string {
	return chargebacktemplate.NormalizeScheduledChargebackAuditCode(item.Code)
}
