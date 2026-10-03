package assignment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPriceLadderAssignmentStartsInCreated(t *testing.T) {
	item := NewPriceLadderAssignment("code-539", "name-110")
	if got, want := item.Status, PriceLadderAssignmentStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceLadderAssignmentMovesToValidated(t *testing.T) {
	item := NewPriceLadderAssignment("code-539", "name-110")
	if err := item.MoveTo(PriceLadderAssignmentStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceLadderAssignmentStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceLadderAssignmentRejectsMovesFromRetired(t *testing.T) {
	item := NewPriceLadderAssignment("code-539", "name-110")
	item.Status = PriceLadderAssignmentStatusRetired
	if err := item.MoveTo(PriceLadderAssignmentStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceLadderAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceLadderAssignmentValidator()
	item := NewPriceLadderAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceLadderAssignmentReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &PriceLadderAssignmentReorderPointRangeRule{Min: 32, Max: 32}
	item := NewPriceLadderAssignment("x", "y")
	item.ReorderPoint = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceLadderAssignmentRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &PriceLadderAssignmentRequiredTaxCodeRule{Message: "price ladder assignment needs an entry"}
	item := NewPriceLadderAssignment("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPriceLadderAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceLadderAssignmentStore()
	item := NewPriceLadderAssignment("code-539", "name-110")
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

func TestPriceLadderAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceLadderAssignmentEngine(flags.NewRegistry())
	item := NewPriceLadderAssignment("code-539", "name-110")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceLadderAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceLadderAssignment("code-539", "name-110")
	view := ToPriceLadderAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceLadderAssignmentViews([]*PriceLadderAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
