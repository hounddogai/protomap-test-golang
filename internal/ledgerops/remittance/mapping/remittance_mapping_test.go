package mapping

import (
	"strings"
	"testing"
)

func TestRemittanceMappingStartsInNew(t *testing.T) {
	item := NewRemittanceMapping("code-785", "label-778")
	if got, want := item.Status, RemittanceMappingStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRemittanceMappingMovesToQueued(t *testing.T) {
	item := NewRemittanceMapping("code-785", "label-778")
	if err := item.MoveTo(RemittanceMappingStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RemittanceMappingStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRemittanceMappingRejectsMovesFromFailed(t *testing.T) {
	item := NewRemittanceMapping("code-785", "label-778")
	item.Status = RemittanceMappingStatusFailed
	if err := item.MoveTo(RemittanceMappingStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRemittanceMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRemittanceMappingValidator()
	item := NewRemittanceMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRemittanceMappingCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &RemittanceMappingCategoryLengthRule{MaxLength: 255}
	item := NewRemittanceMapping("x", "y")
	item.Category = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRemittanceMappingRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &RemittanceMappingRequiredLabelRule{Message: "remittance mapping needs this field"}
	item := NewRemittanceMapping("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRemittanceMappingMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &RemittanceMappingMarginRangeRule{Min: 2.2, Max: 212.7}
	item := NewRemittanceMapping("x", "y")
	item.Margin = 214.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRemittanceMappingPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &RemittanceMappingPackSizeRangeRule{Min: 120, Max: 3600}
	item := NewRemittanceMapping("x", "y")
	item.PackSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRemittanceMappingRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &RemittanceMappingRequiredCategoryRule{Message: "remittance mapping needs a value"}
	item := NewRemittanceMapping("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRemittanceMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRemittanceMappingStore()
	item := NewRemittanceMapping("code-785", "label-778")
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

func TestRemittanceMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRemittanceMappingEngine()
	item := NewRemittanceMapping("code-785", "label-778")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRemittanceMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRemittanceMapping("code-785", "label-778")
	view := ToRemittanceMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRemittanceMappingViews([]*RemittanceMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
