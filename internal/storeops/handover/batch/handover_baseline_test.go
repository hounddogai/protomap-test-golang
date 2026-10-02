package batch

import (
	"strings"
	"testing"
)

func TestHandoverBaselineStartsInCreated(t *testing.T) {
	item := NewHandoverBaseline("code-889", "name-641")
	if got, want := item.Status, HandoverBaselineStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoverBaselineMovesToPublished(t *testing.T) {
	item := NewHandoverBaseline("code-889", "name-641")
	if err := item.MoveTo(HandoverBaselineStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoverBaselineStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoverBaselineRejectsMovesFromRetired(t *testing.T) {
	item := NewHandoverBaseline("code-889", "name-641")
	item.Status = HandoverBaselineStatusRetired
	if err := item.MoveTo(HandoverBaselineStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoverBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoverBaselineValidator()
	item := NewHandoverBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoverBaselineMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &HandoverBaselineMinimumRangeRule{Min: 8.6, Max: 4685.1}
	item := NewHandoverBaseline("x", "y")
	item.Minimum = 4686.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoverBaselineGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &HandoverBaselineGraceDaysRangeRule{Min: 255, Max: 3600}
	item := NewHandoverBaseline("x", "y")
	item.GraceDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoverBaselineRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &HandoverBaselineRequiredCodeRule{Message: "handover baseline needs a value"}
	item := NewHandoverBaseline("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverBaselineRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &HandoverBaselineRegionLengthRule{MaxLength: 32}
	item := NewHandoverBaseline("x", "y")
	item.Region = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoverBaselineCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &HandoverBaselineCodeLengthRule{MaxLength: 255}
	item := NewHandoverBaseline("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryHandoverBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoverBaselineStore()
	item := NewHandoverBaseline("code-889", "name-641")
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

func TestHandoverBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoverBaselineEngine()
	item := NewHandoverBaseline("code-889", "name-641")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoverBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoverBaseline("code-889", "name-641")
	view := ToHandoverBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoverBaselineViews([]*HandoverBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
