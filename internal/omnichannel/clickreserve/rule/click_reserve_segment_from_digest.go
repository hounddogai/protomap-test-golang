package rule

import (
	endlessaisleschedule "github.com/hounddogai/protomap-test-golang/internal/omnichannel/endlessaisle/schedule"
)

func SummarizeEndlessAisleDigestsForSegment(items []*endlessaisleschedule.EndlessAisleDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveClickReserveSegmentsFromDigest(items []*endlessaisleschedule.EndlessAisleDigest) []*ClickReserveSegment {
	out := []*ClickReserveSegment{}
	for _, item := range items {
		derived := NewClickReserveSegment(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AllocateClickReserveSegment(item *ClickReserveSegment) string {
	return endlessaisleschedule.NormalizeEndlessAislePlanCode(item.Code)
}
