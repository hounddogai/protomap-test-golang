package score

import (
	competitorquoterequest "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/request"
)

func SummarizePrimaryCompetitorQuoteTargetsForProposal(items []*competitorquoterequest.PrimaryCompetitorQuoteTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveElasticityProposalsFromTarget(items []*competitorquoterequest.PrimaryCompetitorQuoteTarget) []*ElasticityProposal {
	out := []*ElasticityProposal{}
	for _, item := range items {
		derived := NewElasticityProposal(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectElasticityProposal(item *ElasticityProposal) string {
	return competitorquoterequest.NormalizePrimaryCompetitorQuoteProposalCode(item.Code)
}
