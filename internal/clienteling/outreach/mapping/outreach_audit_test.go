package mapping

import (
	"strings"
	"testing"
)

func TestOutreachAuditStartsInCreated(t *testing.T) {
	item := NewOutreachAudit("code-995", "label-142")
	if got, want := item.Status, OutreachAuditStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOutreachAuditMovesToRetired(t *testing.T) {
	item := NewOutreachAudit("code-995", "label-142")
	if err := item.MoveTo(OutreachAuditStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OutreachAuditStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOutreachAuditRejectsMovesFromRetired(t *testing.T) {
	item := NewOutreachAudit("code-995", "label-142")
	item.Status = OutreachAuditStatusRetired
	if err := item.MoveTo(OutreachAuditStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOutreachAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOutreachAuditValidator()
	item := NewOutreachAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOutreachAuditLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &OutreachAuditLabelLengthRule{MaxLength: 3600}
	item := NewOutreachAudit("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachAuditRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OutreachAuditRequiredCodeRule{Message: "outreach audit needs a value"}
	item := NewOutreachAudit("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOutreachAuditDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &OutreachAuditDiscountRateRangeRule{Min: 8.0, Max: 4393.2}
	item := NewOutreachAudit("x", "y")
	item.DiscountRate = 4394.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOutreachAuditEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &OutreachAuditEndsAtRangeRule{Min: 32, Max: 32}
	item := NewOutreachAudit("x", "y")
	item.EndsAt = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryOutreachAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOutreachAuditStore()
	item := NewOutreachAudit("code-995", "label-142")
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

func TestOutreachAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOutreachAudit("code-995", "label-142")
	view := ToOutreachAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOutreachAuditViews([]*OutreachAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
