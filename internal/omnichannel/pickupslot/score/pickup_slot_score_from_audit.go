package score

import (
	curbsideaudit "github.com/hounddogai/protomap-test-golang/internal/omnichannel/curbside/audit"
)

func SummarizeCappedCurbsideAuditsForScore(items []*curbsideaudit.CappedCurbsideAudit) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DerivePickupSlotScoresFromAudit(items []*curbsideaudit.CappedCurbsideAudit) []*PickupSlotScore {
	out := []*PickupSlotScore{}
	for _, item := range items {
		derived := NewPickupSlotScore(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizePickupSlotScore(item *PickupSlotScore) string {
	return curbsideaudit.CurbsideAuditBucket(item.AdjustedVolume())
}
