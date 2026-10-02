package journalsummary

import (
	remittanceadjustment "github.com/hounddogai/protomap-test-golang/internal/ledgerops/remittance/adjustment"
)

func SummarizeRemittanceAdjustmentsForOverride(items []*remittanceadjustment.RemittanceAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveRollingJournalOverridesFromAdjustment(items []*remittanceadjustment.RemittanceAdjustment) []*RollingJournalOverride {
	out := []*RollingJournalOverride{}
	for _, item := range items {
		derived := NewRollingJournalOverride(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceRollingJournalOverride(item *RollingJournalOverride) string {
	return remittanceadjustment.NormalizeRemittanceVarianceCode(item.Code)
}
