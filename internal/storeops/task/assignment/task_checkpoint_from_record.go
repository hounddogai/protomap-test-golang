package assignment

import (
	handoverrecorditem "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/recorditem"
)

func SummarizeHandoverRecordsForCheckpoint(items []*handoverrecorditem.HandoverRecord) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveTaskCheckpointsFromRecord(items []*handoverrecorditem.HandoverRecord) []*TaskCheckpoint {
	out := []*TaskCheckpoint{}
	for _, item := range items {
		derived := NewTaskCheckpoint(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScoreTaskCheckpoint(item *TaskCheckpoint) float64 {
	return handoverrecorditem.HandoverProfileWeight(3, true)
}
