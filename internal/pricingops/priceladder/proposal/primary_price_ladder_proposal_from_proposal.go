package proposal

import (
	priceladderledger "github.com/hounddogai/protomap-test-golang/internal/pricingops/priceladder/ledger"
)

func SummarizePriceLadderProposalsForProposal(items []*priceladderledger.PriceLadderProposal) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DerivePrimaryPriceLadderProposalsFromProposal(items []*priceladderledger.PriceLadderProposal) []*PrimaryPriceLadderProposal {
	out := []*PrimaryPriceLadderProposal{}
	for _, item := range items {
		derived := NewPrimaryPriceLadderProposal(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SplitPrimaryPriceLadderProposal(item *PrimaryPriceLadderProposal) string {
	return priceladderledger.NormalizePriceLadderLedgerCode(item.Code)
}
