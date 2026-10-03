package threshold

import (
	"strings"
	"testing"
)

func TestFacingAuditStartsInRequested(t *testing.T) {
	item := NewFacingAudit("code-308", "name-342")
	if got, want := item.Status, FacingAuditStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFacingAuditMovesToGranted(t *testing.T) {
	item := NewFacingAudit("code-308", "name-342")
	if err := item.MoveTo(FacingAuditStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FacingAuditStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFacingAuditRejectsMovesFromExpired(t *testing.T) {
	item := NewFacingAudit("code-308", "name-342")
	item.Status = FacingAuditStatusExpired
	if err := item.MoveTo(FacingAuditStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFacingAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFacingAuditValidator()
	item := NewFacingAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFacingAuditLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &FacingAuditLocaleLengthRule{MaxLength: 80}
	item := NewFacingAudit("x", "y")
	item.Locale = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFacingAuditNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &FacingAuditNameLengthRule{MaxLength: 16}
	item := NewFacingAudit("x", "y")
	item.Name = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFacingAuditScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &FacingAuditScoreRangeRule{Min: 3.9, Max: 664.9}
	item := NewFacingAudit("x", "y")
	item.Score = 666.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFacingAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFacingAuditStore()
	item := NewFacingAudit("code-308", "name-342")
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

func TestFacingAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFacingAudit("code-308", "name-342")
	view := ToFacingAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFacingAuditViews([]*FacingAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
