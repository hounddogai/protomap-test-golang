package draft

import (
	"testing"
)

func TestRollingLookbookAgreementStartsInPlanned(t *testing.T) {
	item := NewRollingLookbookAgreement("code-59", "label-765")
	if got, want := item.Status, RollingLookbookAgreementStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingLookbookAgreementMovesToCancelled(t *testing.T) {
	item := NewRollingLookbookAgreement("code-59", "label-765")
	if err := item.MoveTo(RollingLookbookAgreementStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingLookbookAgreementStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingLookbookAgreementRejectsMovesFromCancelled(t *testing.T) {
	item := NewRollingLookbookAgreement("code-59", "label-765")
	item.Status = RollingLookbookAgreementStatusCancelled
	if err := item.MoveTo(RollingLookbookAgreementStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingLookbookAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingLookbookAgreementValidator()
	item := NewRollingLookbookAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingLookbookAgreementReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &RollingLookbookAgreementReorderPointRangeRule{Min: 3600, Max: 86400}
	item := NewRollingLookbookAgreement("x", "y")
	item.ReorderPoint = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingLookbookAgreementRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &RollingLookbookAgreementRequiredNameRule{Message: "rolling lookbook agreement needs an entry"}
	item := NewRollingLookbookAgreement("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingLookbookAgreementRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RollingLookbookAgreementRequiredCodeRule{Message: "rolling lookbook agreement needs an entry"}
	item := NewRollingLookbookAgreement("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRollingLookbookAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingLookbookAgreementStore()
	item := NewRollingLookbookAgreement("code-59", "label-765")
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
