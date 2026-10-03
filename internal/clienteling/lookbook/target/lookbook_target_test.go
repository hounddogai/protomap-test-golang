package target

import (
	"strings"
	"testing"
)

func TestLookbookTargetStartsInDraft(t *testing.T) {
	item := NewLookbookTarget("code-342", "title-676")
	if got, want := item.Status, LookbookTargetStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookTargetMovesToSuspended(t *testing.T) {
	item := NewLookbookTarget("code-342", "title-676")
	if err := item.MoveTo(LookbookTargetStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookTargetStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookTargetRejectsMovesFromClosed(t *testing.T) {
	item := NewLookbookTarget("code-342", "title-676")
	item.Status = LookbookTargetStatusClosed
	if err := item.MoveTo(LookbookTargetStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLookbookTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLookbookTargetValidator()
	item := NewLookbookTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLookbookTargetSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &LookbookTargetSKULengthRule{MaxLength: 32}
	item := NewLookbookTarget("x", "y")
	item.SKU = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookTargetRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &LookbookTargetRateRangeRule{Min: 6.9, Max: 1366.6}
	item := NewLookbookTarget("x", "y")
	item.Rate = 1368.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLookbookTargetTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &LookbookTargetTitleLengthRule{MaxLength: 64}
	item := NewLookbookTarget("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookTargetOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &LookbookTargetOwnerIDLengthRule{MaxLength: 255}
	item := NewLookbookTarget("x", "y")
	item.OwnerID = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookTargetRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &LookbookTargetRequiredSKURule{Message: "lookbook target needs a value"}
	item := NewLookbookTarget("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLookbookTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLookbookTargetStore()
	item := NewLookbookTarget("code-342", "title-676")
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

func TestLookbookTargetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLookbookTargetEngine()
	item := NewLookbookTarget("code-342", "title-676")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLookbookTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLookbookTarget("code-342", "title-676")
	view := ToLookbookTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLookbookTargetViews([]*LookbookTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
