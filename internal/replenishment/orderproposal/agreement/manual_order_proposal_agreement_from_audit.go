package agreement

import (
	safetystockstockallocation "github.com/hounddogai/protomap-test-golang/internal/replenishment/safetystock/stockallocation"
)

func SummarizeSafetyStockAuditsForAgreement(items []*safetystockstockallocation.SafetyStockAudit) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveManualOrderProposalAgreementsFromAudit(items []*safetystockstockallocation.SafetyStockAudit) []*ManualOrderProposalAgreement {
	out := []*ManualOrderProposalAgreement{}
	for _, item := range items {
		derived := NewManualOrderProposalAgreement(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateManualOrderProposalAgreement(item *ManualOrderProposalAgreement) string {
	return safetystockstockallocation.BatchedSafetyStockDraftBucket(item.EffectiveLoad())
}
