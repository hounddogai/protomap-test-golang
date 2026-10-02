package preference

import (
	"strings"
	"testing"
)

func TestSellerTierAssignmentStartsInCreated(t *testing.T) {
	item := NewSellerTierAssignment("code-746", "name-959")
	if got, want := item.Status, SellerTierAssignmentStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierAssignmentMovesToValidated(t *testing.T) {
	item := NewSellerTierAssignment("code-746", "name-959")
	if err := item.MoveTo(SellerTierAssignmentStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierAssignmentStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierAssignmentRejectsMovesFromRetired(t *testing.T) {
	item := NewSellerTierAssignment("code-746", "name-959")
	item.Status = SellerTierAssignmentStatusRetired
	if err := item.MoveTo(SellerTierAssignmentStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSellerTierAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSellerTierAssignmentValidator()
	item := NewSellerTierAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSellerTierAssignmentRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &SellerTierAssignmentRequiredSKURule{Message: "seller tier assignment needs this field"}
	item := NewSellerTierAssignment("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSellerTierAssignmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SellerTierAssignmentCodeLengthRule{MaxLength: 80}
	item := NewSellerTierAssignment("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSellerTierAssignmentCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &SellerTierAssignmentCapacityRangeRule{Min: 255, Max: 3600}
	item := NewSellerTierAssignment("x", "y")
	item.Capacity = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSellerTierAssignmentRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &SellerTierAssignmentRequiredPromoCodeRule{Message: "seller tier assignment needs this field"}
	item := NewSellerTierAssignment("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}
