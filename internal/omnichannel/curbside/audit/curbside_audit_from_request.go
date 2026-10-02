package audit

import (
	curbsiderollup "github.com/hounddogai/protomap-test-golang/internal/omnichannel/curbside/rollup"
)

func SummarizeCurbsideRequestsForAudit(items []*curbsiderollup.CurbsideRequest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveCurbsideAuditsFromRequest(items []*curbsiderollup.CurbsideRequest) []*CurbsideAudit {
	out := []*CurbsideAudit{}
	for _, item := range items {
		derived := NewCurbsideAudit(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeCurbsideAudit(item *CurbsideAudit) float64 {
	return curbsiderollup.DefaultCurbsideVarianceWeight(3, true)
}
