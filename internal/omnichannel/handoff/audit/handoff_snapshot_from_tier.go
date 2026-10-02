package audit

import (
	handoffhandoffpolicy "github.com/hounddogai/protomap-test-golang/internal/omnichannel/handoff/handoffpolicy"
)

func SummarizeTieredHandoffTiersForSnapshot(items []*handoffhandoffpolicy.TieredHandoffTier) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveHandoffSnapshotsFromTier(items []*handoffhandoffpolicy.TieredHandoffTier) []*HandoffSnapshot {
	out := []*HandoffSnapshot{}
	for _, item := range items {
		derived := NewHandoffSnapshot(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AllocateHandoffSnapshot(item *HandoffSnapshot) string {
	return handoffhandoffpolicy.DefaultHandoffTargetBucket(item.AdjustedVolume())
}
