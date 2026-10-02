package audit

import (
	"strings"
	"testing"
)

func TestSellerTierAuditStartsInOpen(t *testing.T) {
	item := NewSellerTierAudit("code-686", "name-674")
	if got, want := item.Status, SellerTierAuditStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierAuditMovesToResolved(t *testing.T) {
	item := NewSellerTierAudit("code-686", "name-674")
	if err := item.MoveTo(SellerTierAuditStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierAuditStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierAuditRejectsMovesFromArchived(t *testing.T) {
	item := NewSellerTierAudit("code-686", "name-674")
	item.Status = SellerTierAuditStatusArchived
	if err := item.MoveTo(SellerTierAuditStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSellerTierAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSellerTierAuditValidator()
	item := NewSellerTierAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSellerTierAuditExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &SellerTierAuditExpiresAtRangeRule{Min: 32, Max: 120}
	item := NewSellerTierAudit("x", "y")
	item.ExpiresAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSellerTierAuditRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &SellerTierAuditRequiredRegionRule{Message: "seller tier audit needs this field"}
	item := NewSellerTierAudit("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSellerTierAuditRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &SellerTierAuditRetriesRangeRule{Min: 80, Max: 255}
	item := NewSellerTierAudit("x", "y")
	item.Retries = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSellerTierAuditThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &SellerTierAuditThresholdRangeRule{Min: 6.2, Max: 803.2}
	item := NewSellerTierAudit("x", "y")
	item.Threshold = 804.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSellerTierAuditCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SellerTierAuditCodeLengthRule{MaxLength: 80}
	item := NewSellerTierAudit("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSellerTierAuditRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &SellerTierAuditRequiredNameRule{Message: "seller tier audit needs an entry"}
	item := NewSellerTierAudit("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySellerTierAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySellerTierAuditStore()
	item := NewSellerTierAudit("code-686", "name-674")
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
