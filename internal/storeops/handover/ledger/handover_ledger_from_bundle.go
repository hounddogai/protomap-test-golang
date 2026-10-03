package ledger

import (
	taskquota "github.com/hounddogai/protomap-test-golang/internal/storeops/task/quota"
)

func SummarizeTaskBundlesForLedger(items []*taskquota.TaskBundle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveHandoverLedgersFromBundle(items []*taskquota.TaskBundle) []*HandoverLedger {
	out := []*HandoverLedger{}
	for _, item := range items {
		derived := NewHandoverLedger(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveHandoverLedger(item *HandoverLedger) string {
	return taskquota.NormalizeTaskSegmentCode(item.Code)
}
