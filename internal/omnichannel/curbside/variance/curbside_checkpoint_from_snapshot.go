package variance

import (
	clickreserveclaim "github.com/hounddogai/protomap-test-golang/internal/omnichannel/clickreserve/claim"
)

func SummarizeClickReserveSnapshotsForCheckpoint(items []*clickreserveclaim.ClickReserveSnapshot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveCurbsideCheckpointsFromSnapshot(items []*clickreserveclaim.ClickReserveSnapshot) []*CurbsideCheckpoint {
	out := []*CurbsideCheckpoint{}
	for _, item := range items {
		derived := NewCurbsideCheckpoint(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceCurbsideCheckpoint(item *CurbsideCheckpoint) string {
	return clickreserveclaim.ClickReserveSnapshotBucket(item.AdjustedValue())
}
