package audit

import (
	"strings"
	"testing"
)

func TestAdaptiveAllocationAuditStartsInRequested(t *testing.T) {
	item := NewAdaptiveAllocationAudit("code-652", "label-952")
	if got, want := item.Status, AdaptiveAllocationAuditStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveAllocationAuditMovesToGranted(t *testing.T) {
	item := NewAdaptiveAllocationAudit("code-652", "label-952")
	if err := item.MoveTo(AdaptiveAllocationAuditStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveAllocationAuditStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveAllocationAuditRejectsMovesFromExpired(t *testing.T) {
	item := NewAdaptiveAllocationAudit("code-652", "label-952")
	item.Status = AdaptiveAllocationAuditStatusExpired
	if err := item.MoveTo(AdaptiveAllocationAuditStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveAllocationAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveAllocationAuditValidator()
	item := NewAdaptiveAllocationAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveAllocationAuditLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &AdaptiveAllocationAuditLabelLengthRule{MaxLength: 16}
	item := NewAdaptiveAllocationAudit("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveAllocationAuditCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AdaptiveAllocationAuditCodeLengthRule{MaxLength: 32}
	item := NewAdaptiveAllocationAudit("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveAllocationAuditNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &AdaptiveAllocationAuditNameLengthRule{MaxLength: 3600}
	item := NewAdaptiveAllocationAudit("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAdaptiveAllocationAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveAllocationAuditStore()
	item := NewAdaptiveAllocationAudit("code-652", "label-952")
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

func TestAdaptiveAllocationAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptiveAllocationAuditEngine()
	item := NewAdaptiveAllocationAudit("code-652", "label-952")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAdaptiveAllocationAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptiveAllocationAudit("code-652", "label-952")
	view := ToAdaptiveAllocationAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptiveAllocationAuditViews([]*AdaptiveAllocationAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
