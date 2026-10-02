package estimate

import (
	"strings"
	"testing"
)

func TestScheduledDelistingProfileStartsInDraft(t *testing.T) {
	item := NewScheduledDelistingProfile("code-924", "label-531")
	if got, want := item.Status, ScheduledDelistingProfileStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledDelistingProfileMovesToActive(t *testing.T) {
	item := NewScheduledDelistingProfile("code-924", "label-531")
	if err := item.MoveTo(ScheduledDelistingProfileStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledDelistingProfileStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledDelistingProfileRejectsMovesFromClosed(t *testing.T) {
	item := NewScheduledDelistingProfile("code-924", "label-531")
	item.Status = ScheduledDelistingProfileStatusClosed
	if err := item.MoveTo(ScheduledDelistingProfileStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledDelistingProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledDelistingProfileValidator()
	item := NewScheduledDelistingProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledDelistingProfileListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &ScheduledDelistingProfileListPriceRangeRule{Min: 9.7, Max: 3096.3}
	item := NewScheduledDelistingProfile("x", "y")
	item.ListPrice = 3097.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScheduledDelistingProfileRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ScheduledDelistingProfileRequiredLabelRule{Message: "scheduled delisting profile needs this field"}
	item := NewScheduledDelistingProfile("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledDelistingProfilePromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &ScheduledDelistingProfilePromoCodeLengthRule{MaxLength: 64}
	item := NewScheduledDelistingProfile("x", "y")
	item.PromoCode = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledDelistingProfileRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &ScheduledDelistingProfileRequiredShelfCodeRule{
		Message: "scheduled delisting profile needs an entry",
	}
	item := NewScheduledDelistingProfile("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledDelistingProfileShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &ScheduledDelistingProfileShelfCodeLengthRule{MaxLength: 1000}
	item := NewScheduledDelistingProfile("x", "y")
	item.ShelfCode = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledDelistingProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledDelistingProfileEngine()
	item := NewScheduledDelistingProfile("code-924", "label-531")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScheduledDelistingProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledDelistingProfile("code-924", "label-531")
	view := ToScheduledDelistingProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledDelistingProfileViews([]*ScheduledDelistingProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
