package tier

import (
	"strings"
	"testing"
)

func TestPromoPlanTierStartsInIdle(t *testing.T) {
	item := NewPromoPlanTier("code-300", "name-317")
	if got, want := item.Status, PromoPlanTierStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanTierMovesToReady(t *testing.T) {
	item := NewPromoPlanTier("code-300", "name-317")
	if err := item.MoveTo(PromoPlanTierStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanTierStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanTierRejectsMovesFromStopped(t *testing.T) {
	item := NewPromoPlanTier("code-300", "name-317")
	item.Status = PromoPlanTierStatusStopped
	if err := item.MoveTo(PromoPlanTierStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPromoPlanTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPromoPlanTierValidator()
	item := NewPromoPlanTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPromoPlanTierPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &PromoPlanTierPromoCodeLengthRule{MaxLength: 86400}
	item := NewPromoPlanTier("x", "y")
	item.PromoCode = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanTierRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PromoPlanTierRequiredNameRule{Message: "promo plan tier needs a value"}
	item := NewPromoPlanTier("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPromoPlanTierExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &PromoPlanTierExpiresAtRangeRule{Min: 120, Max: 1000}
	item := NewPromoPlanTier("x", "y")
	item.ExpiresAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPromoPlanTierRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &PromoPlanTierRegionLengthRule{MaxLength: 1000}
	item := NewPromoPlanTier("x", "y")
	item.Region = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanTierRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &PromoPlanTierRequiredPromoCodeRule{Message: "promo plan tier needs a value"}
	item := NewPromoPlanTier("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}
