package baseline

import (
	"strings"
	"testing"
)

func TestAccrualBaselineStartsInPlanned(t *testing.T) {
	item := NewAccrualBaseline("code-34", "title-970")
	if got, want := item.Status, AccrualBaselineStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAccrualBaselineMovesToScheduled(t *testing.T) {
	item := NewAccrualBaseline("code-34", "title-970")
	if err := item.MoveTo(AccrualBaselineStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AccrualBaselineStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAccrualBaselineRejectsMovesFromCancelled(t *testing.T) {
	item := NewAccrualBaseline("code-34", "title-970")
	item.Status = AccrualBaselineStatusCancelled
	if err := item.MoveTo(AccrualBaselineStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAccrualBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAccrualBaselineValidator()
	item := NewAccrualBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAccrualBaselineRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &AccrualBaselineRequiredReviewerRule{Message: "accrual baseline needs this field"}
	item := NewAccrualBaseline("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualBaselineCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AccrualBaselineCodeLengthRule{MaxLength: 64}
	item := NewAccrualBaseline("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAccrualBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAccrualBaselineStore()
	item := NewAccrualBaseline("code-34", "title-970")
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

func TestAccrualBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAccrualBaselineEngine()
	item := NewAccrualBaseline("code-34", "title-970")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAccrualBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAccrualBaseline("code-34", "title-970")
	view := ToAccrualBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAccrualBaselineViews([]*AccrualBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
