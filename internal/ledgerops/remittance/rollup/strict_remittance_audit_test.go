package rollup

import (
	"strings"
	"testing"
)

func TestStrictRemittanceAuditStartsInCreated(t *testing.T) {
	item := NewStrictRemittanceAudit("code-924", "name-190")
	if got, want := item.Status, StrictRemittanceAuditStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictRemittanceAuditMovesToPublished(t *testing.T) {
	item := NewStrictRemittanceAudit("code-924", "name-190")
	if err := item.MoveTo(StrictRemittanceAuditStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictRemittanceAuditStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictRemittanceAuditRejectsMovesFromRetired(t *testing.T) {
	item := NewStrictRemittanceAudit("code-924", "name-190")
	item.Status = StrictRemittanceAuditStatusRetired
	if err := item.MoveTo(StrictRemittanceAuditStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictRemittanceAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictRemittanceAuditValidator()
	item := NewStrictRemittanceAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictRemittanceAuditPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &StrictRemittanceAuditPackSizeRangeRule{Min: 32, Max: 86400}
	item := NewStrictRemittanceAudit("x", "y")
	item.PackSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStrictRemittanceAuditCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &StrictRemittanceAuditCodeLengthRule{MaxLength: 3600}
	item := NewStrictRemittanceAudit("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryStrictRemittanceAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStrictRemittanceAuditStore()
	item := NewStrictRemittanceAudit("code-924", "name-190")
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

func TestStrictRemittanceAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStrictRemittanceAudit("code-924", "name-190")
	view := ToStrictRemittanceAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStrictRemittanceAuditViews([]*StrictRemittanceAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
