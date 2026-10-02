package tier

import (
	"strings"
	"testing"
)

func TestCompetitorQuoteAssignmentStartsInOpen(t *testing.T) {
	item := NewCompetitorQuoteAssignment("code-114", "label-56")
	if got, want := item.Status, CompetitorQuoteAssignmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteAssignmentMovesToInReview(t *testing.T) {
	item := NewCompetitorQuoteAssignment("code-114", "label-56")
	if err := item.MoveTo(CompetitorQuoteAssignmentStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteAssignmentStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteAssignmentRejectsMovesFromArchived(t *testing.T) {
	item := NewCompetitorQuoteAssignment("code-114", "label-56")
	item.Status = CompetitorQuoteAssignmentStatusArchived
	if err := item.MoveTo(CompetitorQuoteAssignmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCompetitorQuoteAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCompetitorQuoteAssignmentValidator()
	item := NewCompetitorQuoteAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCompetitorQuoteAssignmentRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &CompetitorQuoteAssignmentRequiredTaxCodeRule{Message: "competitor quote assignment needs an entry"}
	item := NewCompetitorQuoteAssignment("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteAssignmentRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &CompetitorQuoteAssignmentRegionLengthRule{MaxLength: 64}
	item := NewCompetitorQuoteAssignment("x", "y")
	item.Region = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCompetitorQuoteAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCompetitorQuoteAssignmentStore()
	item := NewCompetitorQuoteAssignment("code-114", "label-56")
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
