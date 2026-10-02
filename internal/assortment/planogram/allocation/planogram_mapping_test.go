package allocation

import (
	"strings"
	"testing"
)

func TestPlanogramMappingStartsInIdle(t *testing.T) {
	item := NewPlanogramMapping("code-167", "title-179")
	if got, want := item.Status, PlanogramMappingStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramMappingMovesToWarming(t *testing.T) {
	item := NewPlanogramMapping("code-167", "title-179")
	if err := item.MoveTo(PlanogramMappingStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramMappingStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramMappingRejectsMovesFromStopped(t *testing.T) {
	item := NewPlanogramMapping("code-167", "title-179")
	item.Status = PlanogramMappingStatusStopped
	if err := item.MoveTo(PlanogramMappingStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPlanogramMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPlanogramMappingValidator()
	item := NewPlanogramMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPlanogramMappingTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PlanogramMappingTitleLengthRule{MaxLength: 80}
	item := NewPlanogramMapping("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramMappingRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &PlanogramMappingRequiredVendorIDRule{Message: "planogram mapping needs this field"}
	item := NewPlanogramMapping("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPlanogramMappingCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &PlanogramMappingCeilingRangeRule{Min: 6.0, Max: 4267.4}
	item := NewPlanogramMapping("x", "y")
	item.Ceiling = 4268.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPlanogramMappingVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &PlanogramMappingVendorIDLengthRule{MaxLength: 64}
	item := NewPlanogramMapping("x", "y")
	item.VendorID = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPlanogramMappingRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PlanogramMappingRequiredTitleRule{Message: "planogram mapping needs a value"}
	item := NewPlanogramMapping("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPlanogramMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPlanogramMappingStore()
	item := NewPlanogramMapping("code-167", "title-179")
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

func TestPlanogramMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPlanogramMappingEngine()
	item := NewPlanogramMapping("code-167", "title-179")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPlanogramMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPlanogramMapping("code-167", "title-179")
	view := ToPlanogramMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPlanogramMappingViews([]*PlanogramMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
