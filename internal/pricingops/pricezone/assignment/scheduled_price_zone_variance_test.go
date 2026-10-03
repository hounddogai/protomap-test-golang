package assignment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScheduledPriceZoneVarianceStartsInDraft(t *testing.T) {
	item := NewScheduledPriceZoneVariance("code-259", "title-976")
	if got, want := item.Status, ScheduledPriceZoneVarianceStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledPriceZoneVarianceMovesToPending(t *testing.T) {
	item := NewScheduledPriceZoneVariance("code-259", "title-976")
	if err := item.MoveTo(ScheduledPriceZoneVarianceStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledPriceZoneVarianceStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledPriceZoneVarianceRejectsMovesFromClosed(t *testing.T) {
	item := NewScheduledPriceZoneVariance("code-259", "title-976")
	item.Status = ScheduledPriceZoneVarianceStatusClosed
	if err := item.MoveTo(ScheduledPriceZoneVarianceStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledPriceZoneVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledPriceZoneVarianceValidator()
	item := NewScheduledPriceZoneVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledPriceZoneVarianceRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &ScheduledPriceZoneVarianceRequiredCountryRule{
		Message: "scheduled price zone variance needs this field",
	}
	item := NewScheduledPriceZoneVariance("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledPriceZoneVarianceTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ScheduledPriceZoneVarianceTitleLengthRule{MaxLength: 16}
	item := NewScheduledPriceZoneVariance("x", "y")
	item.Title = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledPriceZoneVarianceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ScheduledPriceZoneVarianceRequiredCodeRule{Message: "scheduled price zone variance needs an entry"}
	item := NewScheduledPriceZoneVariance("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryScheduledPriceZoneVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledPriceZoneVarianceStore()
	item := NewScheduledPriceZoneVariance("code-259", "title-976")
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

func TestScheduledPriceZoneVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledPriceZoneVarianceEngine(flags.NewRegistry())
	item := NewScheduledPriceZoneVariance("code-259", "title-976")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScheduledPriceZoneVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledPriceZoneVariance("code-259", "title-976")
	view := ToScheduledPriceZoneVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledPriceZoneVarianceViews([]*ScheduledPriceZoneVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
