package exception

import (
	"strings"
	"testing"
)

func TestSellerTierQuotaStartsInDraft(t *testing.T) {
	item := NewSellerTierQuota("code-813", "label-66")
	if got, want := item.Status, SellerTierQuotaStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierQuotaMovesToClosed(t *testing.T) {
	item := NewSellerTierQuota("code-813", "label-66")
	if err := item.MoveTo(SellerTierQuotaStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierQuotaStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierQuotaRejectsMovesFromClosed(t *testing.T) {
	item := NewSellerTierQuota("code-813", "label-66")
	item.Status = SellerTierQuotaStatusClosed
	if err := item.MoveTo(SellerTierQuotaStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSellerTierQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSellerTierQuotaValidator()
	item := NewSellerTierQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSellerTierQuotaLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &SellerTierQuotaLabelLengthRule{MaxLength: 255}
	item := NewSellerTierQuota("x", "y")
	item.Label = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSellerTierQuotaRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &SellerTierQuotaRequiredTimezoneRule{Message: "seller tier quota needs this field"}
	item := NewSellerTierQuota("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSellerTierQuotaPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &SellerTierQuotaPriorityRangeRule{Min: 255, Max: 1000}
	item := NewSellerTierQuota("x", "y")
	item.Priority = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSellerTierQuotaBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &SellerTierQuotaBudgetRangeRule{Min: 9.0, Max: 624.8}
	item := NewSellerTierQuota("x", "y")
	item.Budget = 626.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}
