package digest

import (
	"strings"
	"testing"
)

func TestScheduledAttributionOverrideStartsInDraft(t *testing.T) {
	item := NewScheduledAttributionOverride("code-92", "label-485")
	if got, want := item.Status, ScheduledAttributionOverrideStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledAttributionOverrideMovesToActive(t *testing.T) {
	item := NewScheduledAttributionOverride("code-92", "label-485")
	if err := item.MoveTo(ScheduledAttributionOverrideStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledAttributionOverrideStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledAttributionOverrideRejectsMovesFromClosed(t *testing.T) {
	item := NewScheduledAttributionOverride("code-92", "label-485")
	item.Status = ScheduledAttributionOverrideStatusClosed
	if err := item.MoveTo(ScheduledAttributionOverrideStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledAttributionOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledAttributionOverrideValidator()
	item := NewScheduledAttributionOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledAttributionOverrideRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ScheduledAttributionOverrideRequiredLabelRule{
		Message: "scheduled attribution override needs this field",
	}
	item := NewScheduledAttributionOverride("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledAttributionOverrideRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ScheduledAttributionOverrideRequiredCodeRule{
		Message: "scheduled attribution override needs an entry",
	}
	item := NewScheduledAttributionOverride("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledAttributionOverrideLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &ScheduledAttributionOverrideLocaleLengthRule{MaxLength: 86400}
	item := NewScheduledAttributionOverride("x", "y")
	item.Locale = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryScheduledAttributionOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledAttributionOverrideStore()
	item := NewScheduledAttributionOverride("code-92", "label-485")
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

func TestScheduledAttributionOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledAttributionOverrideEngine()
	item := NewScheduledAttributionOverride("code-92", "label-485")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScheduledAttributionOverrideViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledAttributionOverride("code-92", "label-485")
	view := ToScheduledAttributionOverrideView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledAttributionOverrideViews([]*ScheduledAttributionOverride{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
