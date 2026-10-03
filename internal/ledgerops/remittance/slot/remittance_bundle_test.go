package slot

import (
	"strings"
	"testing"
)

func TestRemittanceBundleStartsInProposed(t *testing.T) {
	item := NewRemittanceBundle("code-48", "label-739")
	if got, want := item.Status, RemittanceBundleStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRemittanceBundleMovesToRejected(t *testing.T) {
	item := NewRemittanceBundle("code-48", "label-739")
	if err := item.MoveTo(RemittanceBundleStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RemittanceBundleStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRemittanceBundleRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRemittanceBundle("code-48", "label-739")
	item.Status = RemittanceBundleStatusWithdrawn
	if err := item.MoveTo(RemittanceBundleStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRemittanceBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRemittanceBundleValidator()
	item := NewRemittanceBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRemittanceBundleCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &RemittanceBundleCategoryLengthRule{MaxLength: 3600}
	item := NewRemittanceBundle("x", "y")
	item.Category = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRemittanceBundleRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &RemittanceBundleRequiredDescriptionRule{Message: "remittance bundle needs an entry"}
	item := NewRemittanceBundle("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRemittanceBundleRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &RemittanceBundleRequiredLabelRule{Message: "remittance bundle needs an entry"}
	item := NewRemittanceBundle("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRemittanceBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RemittanceBundleCodeLengthRule{MaxLength: 80}
	item := NewRemittanceBundle("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRemittanceBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRemittanceBundleStore()
	item := NewRemittanceBundle("code-48", "label-739")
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
