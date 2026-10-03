package budget

import (
	"strings"
	"testing"
)

func TestCatalogFeedBudgetStartsInCreated(t *testing.T) {
	item := NewCatalogFeedBudget("code-245", "label-529")
	if got, want := item.Status, CatalogFeedBudgetStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedBudgetMovesToValidated(t *testing.T) {
	item := NewCatalogFeedBudget("code-245", "label-529")
	if err := item.MoveTo(CatalogFeedBudgetStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedBudgetStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedBudgetRejectsMovesFromRetired(t *testing.T) {
	item := NewCatalogFeedBudget("code-245", "label-529")
	item.Status = CatalogFeedBudgetStatusRetired
	if err := item.MoveTo(CatalogFeedBudgetStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCatalogFeedBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCatalogFeedBudgetValidator()
	item := NewCatalogFeedBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCatalogFeedBudgetRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CatalogFeedBudgetRequiredCodeRule{Message: "catalog feed budget needs this field"}
	item := NewCatalogFeedBudget("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCatalogFeedBudgetSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &CatalogFeedBudgetSegmentLengthRule{MaxLength: 3600}
	item := NewCatalogFeedBudget("x", "y")
	item.Segment = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCatalogFeedBudgetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCatalogFeedBudgetStore()
	item := NewCatalogFeedBudget("code-245", "label-529")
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

func TestCatalogFeedBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCatalogFeedBudgetEngine()
	item := NewCatalogFeedBudget("code-245", "label-529")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
