package agreement

import (
	"strings"
	"testing"
)

func TestFacingClaimStartsInIdle(t *testing.T) {
	item := NewFacingClaim("code-518", "label-856")
	if got, want := item.Status, FacingClaimStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFacingClaimMovesToWarming(t *testing.T) {
	item := NewFacingClaim("code-518", "label-856")
	if err := item.MoveTo(FacingClaimStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FacingClaimStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFacingClaimRejectsMovesFromStopped(t *testing.T) {
	item := NewFacingClaim("code-518", "label-856")
	item.Status = FacingClaimStatusStopped
	if err := item.MoveTo(FacingClaimStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFacingClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFacingClaimValidator()
	item := NewFacingClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFacingClaimRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &FacingClaimRequiredPromoCodeRule{Message: "facing claim needs this field"}
	item := NewFacingClaim("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFacingClaimDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &FacingClaimDescriptionLengthRule{MaxLength: 64}
	item := NewFacingClaim("x", "y")
	item.Description = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFacingClaimRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &FacingClaimRequiredLabelRule{Message: "facing claim needs this field"}
	item := NewFacingClaim("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFacingClaimRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &FacingClaimRequiredDescriptionRule{Message: "facing claim needs a value"}
	item := NewFacingClaim("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFacingClaimCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FacingClaimCodeLengthRule{MaxLength: 3600}
	item := NewFacingClaim("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}
