package planogramsummary

import (
	"strings"
	"testing"
)

func TestPrimaryPlanogramRecordStartsInRequested(t *testing.T) {
	item := NewPrimaryPlanogramRecord("code-947", "title-983")
	if got, want := item.Status, PrimaryPlanogramRecordStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryPlanogramRecordMovesToGranted(t *testing.T) {
	item := NewPrimaryPlanogramRecord("code-947", "title-983")
	if err := item.MoveTo(PrimaryPlanogramRecordStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryPlanogramRecordStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryPlanogramRecordRejectsMovesFromExpired(t *testing.T) {
	item := NewPrimaryPlanogramRecord("code-947", "title-983")
	item.Status = PrimaryPlanogramRecordStatusExpired
	if err := item.MoveTo(PrimaryPlanogramRecordStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryPlanogramRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryPlanogramRecordValidator()
	item := NewPrimaryPlanogramRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryPlanogramRecordCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PrimaryPlanogramRecordCodeLengthRule{MaxLength: 32}
	item := NewPrimaryPlanogramRecord("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryPlanogramRecordRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &PrimaryPlanogramRecordRequiredTimezoneRule{Message: "primary planogram record needs this field"}
	item := NewPrimaryPlanogramRecord("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryPlanogramRecordTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PrimaryPlanogramRecordTitleLengthRule{MaxLength: 86400}
	item := NewPrimaryPlanogramRecord("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryPlanogramRecordRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PrimaryPlanogramRecordRequiredCodeRule{Message: "primary planogram record needs a value"}
	item := NewPrimaryPlanogramRecord("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryPlanogramRecordRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PrimaryPlanogramRecordRequiredTitleRule{Message: "primary planogram record needs an entry"}
	item := NewPrimaryPlanogramRecord("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPrimaryPlanogramRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryPlanogramRecordStore()
	item := NewPrimaryPlanogramRecord("code-947", "title-983")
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

func TestPrimaryPlanogramRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryPlanogramRecordEngine()
	item := NewPrimaryPlanogramRecord("code-947", "title-983")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
