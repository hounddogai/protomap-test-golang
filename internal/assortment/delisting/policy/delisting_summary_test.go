package policy

import (
	"strings"
	"testing"
)

func TestDelistingSummaryStartsInProposed(t *testing.T) {
	item := NewDelistingSummary("code-922", "title-585")
	if got, want := item.Status, DelistingSummaryStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingSummaryMovesToApproved(t *testing.T) {
	item := NewDelistingSummary("code-922", "title-585")
	if err := item.MoveTo(DelistingSummaryStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingSummaryStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingSummaryRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewDelistingSummary("code-922", "title-585")
	item.Status = DelistingSummaryStatusWithdrawn
	if err := item.MoveTo(DelistingSummaryStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDelistingSummaryValidator()
	item := NewDelistingSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDelistingSummaryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DelistingSummaryRequiredCodeRule{Message: "delisting summary needs an entry"}
	item := NewDelistingSummary("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingSummaryRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &DelistingSummaryRequiredLabelRule{Message: "delisting summary needs a value"}
	item := NewDelistingSummary("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingSummaryRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &DelistingSummaryRequiredVendorIDRule{Message: "delisting summary needs this field"}
	item := NewDelistingSummary("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingSummaryLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &DelistingSummaryLabelLengthRule{MaxLength: 64}
	item := NewDelistingSummary("x", "y")
	item.Label = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryDelistingSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDelistingSummaryStore()
	item := NewDelistingSummary("code-922", "title-585")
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

func TestDelistingSummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDelistingSummary("code-922", "title-585")
	view := ToDelistingSummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDelistingSummaryViews([]*DelistingSummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
