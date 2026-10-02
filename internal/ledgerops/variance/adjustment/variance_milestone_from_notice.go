package adjustment

import (
	reconciliationtier "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/tier"
)

func SummarizeReconciliationNoticesForMilestone(items []*reconciliationtier.ReconciliationNotice) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveVarianceMilestonesFromNotice(items []*reconciliationtier.ReconciliationNotice) []*VarianceMilestone {
	out := []*VarianceMilestone{}
	for _, item := range items {
		derived := NewVarianceMilestone(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankVarianceMilestone(item *VarianceMilestone) string {
	return reconciliationtier.NormalizeScheduledReconciliationSlotCode(item.Code)
}
