package draft

import (
	handoffdigest "github.com/hounddogai/protomap-test-golang/internal/omnichannel/handoff/digest"
)

func SummarizeHandoffDigestsForAudit(items []*handoffdigest.HandoffDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveScheduledShipFromStoreAuditsFromDigest(items []*handoffdigest.HandoffDigest) []*ScheduledShipFromStoreAudit {
	out := []*ScheduledShipFromStoreAudit{}
	for _, item := range items {
		derived := NewScheduledShipFromStoreAudit(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchScheduledShipFromStoreAudit(item *ScheduledShipFromStoreAudit) float64 {
	return handoffdigest.HandoffAllocationWeight(6, true)
}
