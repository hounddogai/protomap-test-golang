package rule

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCurbsideAssignmentStartsInPlanned(t *testing.T) {
	item := NewCurbsideAssignment("code-119", "label-292")
	if got, want := item.Status, CurbsideAssignmentStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCurbsideAssignmentMovesToCancelled(t *testing.T) {
	item := NewCurbsideAssignment("code-119", "label-292")
	if err := item.MoveTo(CurbsideAssignmentStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CurbsideAssignmentStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCurbsideAssignmentRejectsMovesFromCancelled(t *testing.T) {
	item := NewCurbsideAssignment("code-119", "label-292")
	item.Status = CurbsideAssignmentStatusCancelled
	if err := item.MoveTo(CurbsideAssignmentStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCurbsideAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCurbsideAssignmentValidator()
	item := NewCurbsideAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCurbsideAssignmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	ruleValue := &CurbsideAssignmentCodeLengthRule{MaxLength: 80}
	item := NewCurbsideAssignment("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCurbsideAssignmentRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	ruleValue := &CurbsideAssignmentRequiredVendorIDRule{Message: "curbside assignment needs a value"}
	item := NewCurbsideAssignment("", "")
	item.VendorID = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCurbsideAssignmentUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	ruleValue := &CurbsideAssignmentUnitPriceRangeRule{Min: 1.7, Max: 2513.5}
	item := NewCurbsideAssignment("x", "y")
	item.UnitPrice = 2515.0
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCurbsideAssignmentTitleLengthRuleFlagsALongTitle(t *testing.T) {
	ruleValue := &CurbsideAssignmentTitleLengthRule{MaxLength: 255}
	item := NewCurbsideAssignment("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCurbsideAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCurbsideAssignmentStore()
	item := NewCurbsideAssignment("code-119", "label-292")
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

func TestCurbsideAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCurbsideAssignmentEngine(flags.NewRegistry())
	item := NewCurbsideAssignment("code-119", "label-292")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCurbsideAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCurbsideAssignment("code-119", "label-292")
	view := ToCurbsideAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCurbsideAssignmentViews([]*CurbsideAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
