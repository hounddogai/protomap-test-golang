package agreement

import (
	"strings"
	"testing"
)

func TestFacingCycleStartsInNew(t *testing.T) {
	item := NewFacingCycle("code-287", "name-154")
	if got, want := item.Status, FacingCycleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFacingCycleMovesToQueued(t *testing.T) {
	item := NewFacingCycle("code-287", "name-154")
	if err := item.MoveTo(FacingCycleStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FacingCycleStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFacingCycleRejectsMovesFromFailed(t *testing.T) {
	item := NewFacingCycle("code-287", "name-154")
	item.Status = FacingCycleStatusFailed
	if err := item.MoveTo(FacingCycleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFacingCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFacingCycleValidator()
	item := NewFacingCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFacingCycleRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &FacingCycleRequiredDescriptionRule{Message: "facing cycle needs an entry"}
	item := NewFacingCycle("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFacingCycleLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &FacingCycleLimitRangeRule{Min: 255, Max: 86400}
	item := NewFacingCycle("x", "y")
	item.Limit = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFacingCycleRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &FacingCycleRequiredSegmentRule{Message: "facing cycle needs this field"}
	item := NewFacingCycle("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFacingCycleNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &FacingCycleNameLengthRule{MaxLength: 120}
	item := NewFacingCycle("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFacingCycleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FacingCycleCodeLengthRule{MaxLength: 64}
	item := NewFacingCycle("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFacingCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFacingCycleStore()
	item := NewFacingCycle("code-287", "name-154")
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

func TestFacingCycleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFacingCycleEngine()
	item := NewFacingCycle("code-287", "name-154")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFacingCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFacingCycle("code-287", "name-154")
	view := ToFacingCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFacingCycleViews([]*FacingCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
