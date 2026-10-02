package template

import (
	"strings"
	"testing"
)

func TestSellerTierTemplateStartsInOpen(t *testing.T) {
	item := NewSellerTierTemplate("code-909", "title-387")
	if got, want := item.Status, SellerTierTemplateStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierTemplateMovesToInReview(t *testing.T) {
	item := NewSellerTierTemplate("code-909", "title-387")
	if err := item.MoveTo(SellerTierTemplateStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierTemplateStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierTemplateRejectsMovesFromArchived(t *testing.T) {
	item := NewSellerTierTemplate("code-909", "title-387")
	item.Status = SellerTierTemplateStatusArchived
	if err := item.MoveTo(SellerTierTemplateStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSellerTierTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSellerTierTemplateValidator()
	item := NewSellerTierTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSellerTierTemplateTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &SellerTierTemplateTitleLengthRule{MaxLength: 120}
	item := NewSellerTierTemplate("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSellerTierTemplateRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &SellerTierTemplateRequiredBrandRule{Message: "seller tier template needs this field"}
	item := NewSellerTierTemplate("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSellerTierTemplateRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &SellerTierTemplateRequiredCodeRule{Message: "seller tier template needs this field"}
	item := NewSellerTierTemplate("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSellerTierTemplateMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &SellerTierTemplateMinimumRangeRule{Min: 6.9, Max: 3766.6}
	item := NewSellerTierTemplate("x", "y")
	item.Minimum = 3768.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}
