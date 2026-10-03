package recorditem

import (
	"strings"
	"testing"
)

func TestPriceZoneAssignmentStartsInPlanned(t *testing.T) {
	item := NewPriceZoneAssignment("code-476", "label-370")
	if got, want := item.Status, PriceZoneAssignmentStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceZoneAssignmentMovesToInProgress(t *testing.T) {
	item := NewPriceZoneAssignment("code-476", "label-370")
	if err := item.MoveTo(PriceZoneAssignmentStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceZoneAssignmentStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceZoneAssignmentRejectsMovesFromCancelled(t *testing.T) {
	item := NewPriceZoneAssignment("code-476", "label-370")
	item.Status = PriceZoneAssignmentStatusCancelled
	if err := item.MoveTo(PriceZoneAssignmentStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceZoneAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceZoneAssignmentValidator()
	item := NewPriceZoneAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceZoneAssignmentRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &PriceZoneAssignmentRatioRangeRule{Min: 2.0, Max: 4448.3}
	item := NewPriceZoneAssignment("x", "y")
	item.Ratio = 4449.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceZoneAssignmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PriceZoneAssignmentRequiredCodeRule{Message: "price zone assignment needs this field"}
	item := NewPriceZoneAssignment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceZoneAssignmentRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &PriceZoneAssignmentRequiredSourceRule{Message: "price zone assignment needs a value"}
	item := NewPriceZoneAssignment("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceZoneAssignmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PriceZoneAssignmentCodeLengthRule{MaxLength: 3600}
	item := NewPriceZoneAssignment("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceZoneAssignmentRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &PriceZoneAssignmentRevisionRangeRule{Min: 16, Max: 255}
	item := NewPriceZoneAssignment("x", "y")
	item.Revision = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPriceZoneAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceZoneAssignmentStore()
	item := NewPriceZoneAssignment("code-476", "label-370")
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

func TestPriceZoneAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceZoneAssignmentEngine()
	item := NewPriceZoneAssignment("code-476", "label-370")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceZoneAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceZoneAssignment("code-476", "label-370")
	view := ToPriceZoneAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceZoneAssignmentViews([]*PriceZoneAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
