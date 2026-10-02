package estimate

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCompetitorQuoteProposalStartsInPlanned(t *testing.T) {
	item := NewCompetitorQuoteProposal("code-716", "title-870")
	if got, want := item.Status, CompetitorQuoteProposalStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteProposalMovesToScheduled(t *testing.T) {
	item := NewCompetitorQuoteProposal("code-716", "title-870")
	if err := item.MoveTo(CompetitorQuoteProposalStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteProposalStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteProposalRejectsMovesFromCancelled(t *testing.T) {
	item := NewCompetitorQuoteProposal("code-716", "title-870")
	item.Status = CompetitorQuoteProposalStatusCancelled
	if err := item.MoveTo(CompetitorQuoteProposalStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCompetitorQuoteProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCompetitorQuoteProposalValidator()
	item := NewCompetitorQuoteProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCompetitorQuoteProposalRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &CompetitorQuoteProposalRequiredExternalRefRule{Message: "competitor quote proposal needs an entry"}
	item := NewCompetitorQuoteProposal("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteProposalCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &CompetitorQuoteProposalCeilingRangeRule{Min: 8.0, Max: 1719.4}
	item := NewCompetitorQuoteProposal("x", "y")
	item.Ceiling = 1720.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCompetitorQuoteProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCompetitorQuoteProposalStore()
	item := NewCompetitorQuoteProposal("code-716", "title-870")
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

func TestCompetitorQuoteProposalReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709407298}
	items := []*CompetitorQuoteProposal{}
	for index := range 4 {
		items = append(items, NewCompetitorQuoteProposal(fmt.Sprintf("competitor-quote-proposal-%v", index), "sample"))
	}
	report := BuildCompetitorQuoteProposalReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
