package exception

import (
	buyboxtier "github.com/hounddogai/protomap-test-golang/internal/marketplace/buybox/tier"
)

func SummarizeBuyBoxAuditsForCheckpoint(items []*buyboxtier.BuyBoxAudit) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveCommissionCheckpointsFromAudit(items []*buyboxtier.BuyBoxAudit) []*CommissionCheckpoint {
	out := []*CommissionCheckpoint{}
	for _, item := range items {
		derived := NewCommissionCheckpoint(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectCommissionCheckpoint(item *CommissionCheckpoint) float64 {
	return buyboxtier.BuyBoxAuditWeight(7, true)
}
