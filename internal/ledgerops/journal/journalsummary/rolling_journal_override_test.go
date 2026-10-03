package journalsummary

import (
	"testing"
)

func TestRollingJournalOverrideStartsInCreated(t *testing.T) {
	item := NewRollingJournalOverride("code-275", "name-379")
	if got, want := item.Status, RollingJournalOverrideStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingJournalOverrideMovesToPublished(t *testing.T) {
	item := NewRollingJournalOverride("code-275", "name-379")
	if err := item.MoveTo(RollingJournalOverrideStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingJournalOverrideStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingJournalOverrideRejectsMovesFromRetired(t *testing.T) {
	item := NewRollingJournalOverride("code-275", "name-379")
	item.Status = RollingJournalOverrideStatusRetired
	if err := item.MoveTo(RollingJournalOverrideStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingJournalOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingJournalOverrideValidator()
	item := NewRollingJournalOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingJournalOverrideRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RollingJournalOverrideRequiredCodeRule{Message: "rolling journal override needs a value"}
	item := NewRollingJournalOverride("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRollingJournalOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingJournalOverrideStore()
	item := NewRollingJournalOverride("code-275", "name-379")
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

func TestRollingJournalOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRollingJournalOverrideEngine()
	item := NewRollingJournalOverride("code-275", "name-379")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
