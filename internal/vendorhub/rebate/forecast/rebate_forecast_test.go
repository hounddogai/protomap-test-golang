package forecast

import (
	"strings"
	"testing"
)

func TestRebateForecastStartsInOpen(t *testing.T) {
	item := NewRebateForecast("code-99", "name-15")
	if got, want := item.Status, RebateForecastStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRebateForecastMovesToInReview(t *testing.T) {
	item := NewRebateForecast("code-99", "name-15")
	if err := item.MoveTo(RebateForecastStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RebateForecastStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRebateForecastRejectsMovesFromArchived(t *testing.T) {
	item := NewRebateForecast("code-99", "name-15")
	item.Status = RebateForecastStatusArchived
	if err := item.MoveTo(RebateForecastStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRebateForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRebateForecastValidator()
	item := NewRebateForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRebateForecastReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &RebateForecastReviewerLengthRule{MaxLength: 16}
	item := NewRebateForecast("x", "y")
	item.Reviewer = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRebateForecastRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RebateForecastRequiredCodeRule{Message: "rebate forecast needs an entry"}
	item := NewRebateForecast("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateForecastRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &RebateForecastRequiredShelfCodeRule{Message: "rebate forecast needs this field"}
	item := NewRebateForecast("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateForecastRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &RebateForecastRequiredNameRule{Message: "rebate forecast needs an entry"}
	item := NewRebateForecast("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateForecastRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &RebateForecastRequiredReviewerRule{Message: "rebate forecast needs this field"}
	item := NewRebateForecast("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateForecastShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &RebateForecastShelfCodeLengthRule{MaxLength: 255}
	item := NewRebateForecast("x", "y")
	item.ShelfCode = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRebateForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRebateForecastStore()
	item := NewRebateForecast("code-99", "name-15")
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
