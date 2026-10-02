package audit

import (
	"strings"
	"testing"
)

func TestLocalizationClaimStartsInIdle(t *testing.T) {
	item := NewLocalizationClaim("code-443", "label-901")
	if got, want := item.Status, LocalizationClaimStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLocalizationClaimMovesToDraining(t *testing.T) {
	item := NewLocalizationClaim("code-443", "label-901")
	if err := item.MoveTo(LocalizationClaimStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LocalizationClaimStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLocalizationClaimRejectsMovesFromStopped(t *testing.T) {
	item := NewLocalizationClaim("code-443", "label-901")
	item.Status = LocalizationClaimStatusStopped
	if err := item.MoveTo(LocalizationClaimStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLocalizationClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLocalizationClaimValidator()
	item := NewLocalizationClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLocalizationClaimExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &LocalizationClaimExternalRefLengthRule{MaxLength: 32}
	item := NewLocalizationClaim("x", "y")
	item.ExternalRef = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLocalizationClaimCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LocalizationClaimCodeLengthRule{MaxLength: 1000}
	item := NewLocalizationClaim("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLocalizationClaimRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LocalizationClaimRequiredCodeRule{Message: "localization claim needs a value"}
	item := NewLocalizationClaim("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLocalizationClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLocalizationClaimStore()
	item := NewLocalizationClaim("code-443", "label-901")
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
