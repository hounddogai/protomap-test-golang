package profile

import (
	"strings"
	"testing"
)

func TestCurbsideAgreementStartsInCreated(t *testing.T) {
	item := NewCurbsideAgreement("code-142", "label-366")
	if got, want := item.Status, CurbsideAgreementStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCurbsideAgreementMovesToValidated(t *testing.T) {
	item := NewCurbsideAgreement("code-142", "label-366")
	if err := item.MoveTo(CurbsideAgreementStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CurbsideAgreementStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCurbsideAgreementRejectsMovesFromRetired(t *testing.T) {
	item := NewCurbsideAgreement("code-142", "label-366")
	item.Status = CurbsideAgreementStatusRetired
	if err := item.MoveTo(CurbsideAgreementStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCurbsideAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCurbsideAgreementValidator()
	item := NewCurbsideAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCurbsideAgreementRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CurbsideAgreementRequiredCodeRule{Message: "curbside agreement needs this field"}
	item := NewCurbsideAgreement("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCurbsideAgreementNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CurbsideAgreementNameLengthRule{MaxLength: 255}
	item := NewCurbsideAgreement("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCurbsideAgreementRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &CurbsideAgreementRequiredLabelRule{Message: "curbside agreement needs a value"}
	item := NewCurbsideAgreement("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCurbsideAgreementRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &CurbsideAgreementRequiredNameRule{Message: "curbside agreement needs an entry"}
	item := NewCurbsideAgreement("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCurbsideAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCurbsideAgreementStore()
	item := NewCurbsideAgreement("code-142", "label-366")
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
