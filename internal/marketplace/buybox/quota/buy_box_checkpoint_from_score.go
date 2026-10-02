package quota

import (
	commissionaudit "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/audit"
)

func SummarizeDefaultCommissionScoresForCheckpoint(items []*commissionaudit.DefaultCommissionScore) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveBuyBoxCheckpointsFromScore(items []*commissionaudit.DefaultCommissionScore) []*BuyBoxCheckpoint {
	out := []*BuyBoxCheckpoint{}
	for _, item := range items {
		derived := NewBuyBoxCheckpoint(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectBuyBoxCheckpoint(item *BuyBoxCheckpoint) string {
	return commissionaudit.NormalizeDefaultCommissionScoreCode(item.Code)
}
