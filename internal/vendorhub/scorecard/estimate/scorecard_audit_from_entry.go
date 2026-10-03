package estimate

import (
	rebateentry "github.com/hounddogai/protomap-test-golang/internal/vendorhub/rebate/entry"
)

func SummarizeRebateEntriesForAudit(items []*rebateentry.RebateEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveScorecardAuditsFromEntry(items []*rebateentry.RebateEntry) []*ScorecardAudit {
	out := []*ScorecardAudit{}
	for _, item := range items {
		derived := NewScorecardAudit(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveScorecardAudit(item *ScorecardAudit) string {
	return rebateentry.CappedRebateReservationBucket(item.NetVolume())
}
