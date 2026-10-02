package recorditem

import (
	markdownaudit "github.com/hounddogai/protomap-test-golang/internal/storeops/markdown/audit"
)

func SummarizeMarkdownAuditsForProfile(items []*markdownaudit.MarkdownAudit) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveHandoverProfilesFromAudit(items []*markdownaudit.MarkdownAudit) []*HandoverProfile {
	out := []*HandoverProfile{}
	for _, item := range items {
		derived := NewHandoverProfile(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func RankHandoverProfile(item *HandoverProfile) string {
	return markdownaudit.MarkdownAuditBucket(item.WeightedTotal())
}
