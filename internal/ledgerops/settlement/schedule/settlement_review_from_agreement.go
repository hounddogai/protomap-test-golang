package schedule

import (
	settlementagreement "github.com/hounddogai/protomap-test-golang/internal/ledgerops/settlement/agreement"
)

func SummarizeCappedSettlementAgreementsForReview(items []*settlementagreement.CappedSettlementAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveSettlementReviewsFromAgreement(items []*settlementagreement.CappedSettlementAgreement) []*SettlementReview {
	out := []*SettlementReview{}
	for _, item := range items {
		derived := NewSettlementReview(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SummarizeSettlementReview(item *SettlementReview) string {
	return settlementagreement.ClassifySettlementMilestone(item.ProjectedLoad())
}
