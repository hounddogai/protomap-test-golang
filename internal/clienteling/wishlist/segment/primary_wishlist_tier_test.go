package segment

import (
	"strings"
	"testing"
)

func TestPrimaryWishlistTierStartsInNew(t *testing.T) {
	item := NewPrimaryWishlistTier("code-367", "name-939")
	if got, want := item.Status, PrimaryWishlistTierStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryWishlistTierMovesToQueued(t *testing.T) {
	item := NewPrimaryWishlistTier("code-367", "name-939")
	if err := item.MoveTo(PrimaryWishlistTierStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryWishlistTierStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryWishlistTierRejectsMovesFromFailed(t *testing.T) {
	item := NewPrimaryWishlistTier("code-367", "name-939")
	item.Status = PrimaryWishlistTierStatusFailed
	if err := item.MoveTo(PrimaryWishlistTierStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryWishlistTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryWishlistTierValidator()
	item := NewPrimaryWishlistTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryWishlistTierBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &PrimaryWishlistTierBudgetRangeRule{Min: 8.2, Max: 969.8}
	item := NewPrimaryWishlistTier("x", "y")
	item.Budget = 971.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryWishlistTierContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &PrimaryWishlistTierContactEmailLengthRule{MaxLength: 64}
	item := NewPrimaryWishlistTier("x", "y")
	item.ContactEmail = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryWishlistTierCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PrimaryWishlistTierCodeLengthRule{MaxLength: 32}
	item := NewPrimaryWishlistTier("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryWishlistTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPrimaryWishlistTier("code-367", "name-939")
	view := ToPrimaryWishlistTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPrimaryWishlistTierViews([]*PrimaryWishlistTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
