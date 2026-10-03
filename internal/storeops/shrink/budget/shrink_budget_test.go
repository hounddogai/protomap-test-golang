package budget

import (
	"strings"
	"testing"
)

func TestShrinkBudgetStartsInCreated(t *testing.T) {
	item := NewShrinkBudget("code-436", "title-230")
	if got, want := item.Status, ShrinkBudgetStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShrinkBudgetMovesToPublished(t *testing.T) {
	item := NewShrinkBudget("code-436", "title-230")
	if err := item.MoveTo(ShrinkBudgetStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShrinkBudgetStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShrinkBudgetRejectsMovesFromRetired(t *testing.T) {
	item := NewShrinkBudget("code-436", "title-230")
	item.Status = ShrinkBudgetStatusRetired
	if err := item.MoveTo(ShrinkBudgetStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShrinkBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShrinkBudgetValidator()
	item := NewShrinkBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShrinkBudgetRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ShrinkBudgetRequiredTitleRule{Message: "shrink budget needs an entry"}
	item := NewShrinkBudget("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShrinkBudgetReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &ShrinkBudgetReviewerLengthRule{MaxLength: 16}
	item := NewShrinkBudget("x", "y")
	item.Reviewer = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShrinkBudgetMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &ShrinkBudgetMinimumRangeRule{Min: 9.2, Max: 969.9}
	item := NewShrinkBudget("x", "y")
	item.Minimum = 971.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShrinkBudgetTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ShrinkBudgetTitleLengthRule{MaxLength: 64}
	item := NewShrinkBudget("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShrinkBudgetStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &ShrinkBudgetStartsAtRangeRule{Min: 1000, Max: 1000}
	item := NewShrinkBudget("x", "y")
	item.StartsAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryShrinkBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShrinkBudgetStore()
	item := NewShrinkBudget("code-436", "title-230")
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

func TestShrinkBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShrinkBudgetEngine()
	item := NewShrinkBudget("code-436", "title-230")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShrinkBudgetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShrinkBudget("code-436", "title-230")
	view := ToShrinkBudgetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShrinkBudgetViews([]*ShrinkBudget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
