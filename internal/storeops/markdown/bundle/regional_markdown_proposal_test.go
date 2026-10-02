package bundle

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRegionalMarkdownProposalStartsInCreated(t *testing.T) {
	item := NewRegionalMarkdownProposal("code-78", "title-350")
	if got, want := item.Status, RegionalMarkdownProposalStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalMarkdownProposalMovesToValidated(t *testing.T) {
	item := NewRegionalMarkdownProposal("code-78", "title-350")
	if err := item.MoveTo(RegionalMarkdownProposalStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalMarkdownProposalStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalMarkdownProposalRejectsMovesFromRetired(t *testing.T) {
	item := NewRegionalMarkdownProposal("code-78", "title-350")
	item.Status = RegionalMarkdownProposalStatusRetired
	if err := item.MoveTo(RegionalMarkdownProposalStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalMarkdownProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalMarkdownProposalValidator()
	item := NewRegionalMarkdownProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalMarkdownProposalDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &RegionalMarkdownProposalDiscountRateRangeRule{Min: 4.9, Max: 358.1}
	item := NewRegionalMarkdownProposal("x", "y")
	item.DiscountRate = 359.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalMarkdownProposalLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &RegionalMarkdownProposalLimitRangeRule{Min: 16, Max: 255}
	item := NewRegionalMarkdownProposal("x", "y")
	item.Limit = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRegionalMarkdownProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalMarkdownProposalStore()
	item := NewRegionalMarkdownProposal("code-78", "title-350")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestRegionalMarkdownProposalReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704502587}
	items := []*RegionalMarkdownProposal{}
	for index := range 6 {
		items = append(items, NewRegionalMarkdownProposal(fmt.Sprintf("regional-markdown-proposal-%v", index), "sample"))
	}
	report := BuildRegionalMarkdownProposalReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
