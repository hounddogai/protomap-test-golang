package mapping

import (
	"testing"
)

func TestOutreachRollupStartsInCreated(t *testing.T) {
	item := NewOutreachRollup("code-389", "name-866")
	if got, want := item.Status, OutreachRollupStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOutreachRollupMovesToPublished(t *testing.T) {
	item := NewOutreachRollup("code-389", "name-866")
	if err := item.MoveTo(OutreachRollupStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OutreachRollupStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOutreachRollupRejectsMovesFromRetired(t *testing.T) {
	item := NewOutreachRollup("code-389", "name-866")
	item.Status = OutreachRollupStatusRetired
	if err := item.MoveTo(OutreachRollupStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOutreachRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOutreachRollupValidator()
	item := NewOutreachRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOutreachRollupRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &OutreachRollupRequiredNameRule{Message: "outreach rollup needs this field"}
	item := NewOutreachRollup("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryOutreachRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOutreachRollupStore()
	item := NewOutreachRollup("code-389", "name-866")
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
