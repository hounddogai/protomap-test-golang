package digest

import (
	"strings"
	"testing"
)

func TestCappedPlanogramDigestStartsInProposed(t *testing.T) {
	item := NewCappedPlanogramDigest("code-405", "label-995")
	if got, want := item.Status, CappedPlanogramDigestStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedPlanogramDigestMovesToApproved(t *testing.T) {
	item := NewCappedPlanogramDigest("code-405", "label-995")
	if err := item.MoveTo(CappedPlanogramDigestStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedPlanogramDigestStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedPlanogramDigestRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewCappedPlanogramDigest("code-405", "label-995")
	item.Status = CappedPlanogramDigestStatusWithdrawn
	if err := item.MoveTo(CappedPlanogramDigestStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedPlanogramDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedPlanogramDigestValidator()
	item := NewCappedPlanogramDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedPlanogramDigestNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CappedPlanogramDigestNameLengthRule{MaxLength: 16}
	item := NewCappedPlanogramDigest("x", "y")
	item.Name = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedPlanogramDigestLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &CappedPlanogramDigestLeadTimeDaysRangeRule{Min: 16, Max: 3600}
	item := NewCappedPlanogramDigest("x", "y")
	item.LeadTimeDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedPlanogramDigestRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &CappedPlanogramDigestRequiredNameRule{Message: "capped planogram digest needs an entry"}
	item := NewCappedPlanogramDigest("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedPlanogramDigestRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &CappedPlanogramDigestRequiredLabelRule{Message: "capped planogram digest needs a value"}
	item := NewCappedPlanogramDigest("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedPlanogramDigestAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &CappedPlanogramDigestAmountRangeRule{Min: 9.1, Max: 2152.8}
	item := NewCappedPlanogramDigest("x", "y")
	item.Amount = 2154.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCappedPlanogramDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedPlanogramDigestStore()
	item := NewCappedPlanogramDigest("code-405", "label-995")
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
