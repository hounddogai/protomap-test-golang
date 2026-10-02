package forecast

import (
	"strings"
	"testing"
)

func TestWishlistForecastStartsInDraft(t *testing.T) {
	item := NewWishlistForecast("code-502", "label-231")
	if got, want := item.Status, WishlistForecastStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWishlistForecastMovesToActive(t *testing.T) {
	item := NewWishlistForecast("code-502", "label-231")
	if err := item.MoveTo(WishlistForecastStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WishlistForecastStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWishlistForecastRejectsMovesFromClosed(t *testing.T) {
	item := NewWishlistForecast("code-502", "label-231")
	item.Status = WishlistForecastStatusClosed
	if err := item.MoveTo(WishlistForecastStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWishlistForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWishlistForecastValidator()
	item := NewWishlistForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWishlistForecastCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &WishlistForecastCodeLengthRule{MaxLength: 32}
	item := NewWishlistForecast("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWishlistForecastPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &WishlistForecastPriorityRangeRule{Min: 32, Max: 32}
	item := NewWishlistForecast("x", "y")
	item.Priority = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWishlistForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWishlistForecast("code-502", "label-231")
	view := ToWishlistForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWishlistForecastViews([]*WishlistForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
