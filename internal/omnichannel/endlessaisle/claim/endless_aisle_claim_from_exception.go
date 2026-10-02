package claim

import (
	curbsideprofile "github.com/hounddogai/protomap-test-golang/internal/omnichannel/curbside/profile"
)

func SummarizeCurbsideExceptionsForClaim(items []*curbsideprofile.CurbsideException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveEndlessAisleClaimsFromException(items []*curbsideprofile.CurbsideException) []*EndlessAisleClaim {
	out := []*EndlessAisleClaim{}
	for _, item := range items {
		derived := NewEndlessAisleClaim(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeEndlessAisleClaim(item *EndlessAisleClaim) float64 {
	return curbsideprofile.CurbsideExceptionWeight(8, true)
}
