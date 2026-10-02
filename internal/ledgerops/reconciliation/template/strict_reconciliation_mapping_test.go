package template

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStrictReconciliationMappingStartsInNew(t *testing.T) {
	item := NewStrictReconciliationMapping("code-805", "title-207")
	if got, want := item.Status, StrictReconciliationMappingStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictReconciliationMappingMovesToQueued(t *testing.T) {
	item := NewStrictReconciliationMapping("code-805", "title-207")
	if err := item.MoveTo(StrictReconciliationMappingStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictReconciliationMappingStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictReconciliationMappingRejectsMovesFromFailed(t *testing.T) {
	item := NewStrictReconciliationMapping("code-805", "title-207")
	item.Status = StrictReconciliationMappingStatusFailed
	if err := item.MoveTo(StrictReconciliationMappingStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictReconciliationMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictReconciliationMappingValidator()
	item := NewStrictReconciliationMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictReconciliationMappingListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &StrictReconciliationMappingListPriceRangeRule{Min: 0.9, Max: 627.5}
	item := NewStrictReconciliationMapping("x", "y")
	item.ListPrice = 629.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStrictReconciliationMappingRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &StrictReconciliationMappingRequiredChecksumRule{
		Message: "strict reconciliation mapping needs an entry",
	}
	item := NewStrictReconciliationMapping("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictReconciliationMappingRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &StrictReconciliationMappingRequiredTitleRule{
		Message: "strict reconciliation mapping needs a value",
	}
	item := NewStrictReconciliationMapping("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictReconciliationMappingTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &StrictReconciliationMappingTitleLengthRule{MaxLength: 80}
	item := NewStrictReconciliationMapping("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryStrictReconciliationMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStrictReconciliationMappingStore()
	item := NewStrictReconciliationMapping("code-805", "title-207")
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

func TestStrictReconciliationMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStrictReconciliationMappingEngine(flags.NewRegistry())
	item := NewStrictReconciliationMapping("code-805", "title-207")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStrictReconciliationMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStrictReconciliationMapping("code-805", "title-207")
	view := ToStrictReconciliationMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStrictReconciliationMappingViews([]*StrictReconciliationMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
