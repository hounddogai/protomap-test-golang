package checkpoint

import (
	handoffexception "github.com/hounddogai/protomap-test-golang/internal/omnichannel/handoff/exception"
)

func SummarizeHandoffRollupsForCheckpoint(items []*handoffexception.HandoffRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveHandoffCheckpointsFromRollup(items []*handoffexception.HandoffRollup) []*HandoffCheckpoint {
	out := []*HandoffCheckpoint{}
	for _, item := range items {
		derived := NewHandoffCheckpoint(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolveHandoffCheckpoint(item *HandoffCheckpoint) string {
	return handoffexception.ClassifyHandoffRollup(item.MeasuredValue())
}
