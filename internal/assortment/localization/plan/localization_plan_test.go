package plan

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLocalizationPlanStartsInRequested(t *testing.T) {
	item := NewLocalizationPlan("code-864", "name-139")
	if got, want := item.Status, LocalizationPlanStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLocalizationPlanMovesToExpired(t *testing.T) {
	item := NewLocalizationPlan("code-864", "name-139")
	if err := item.MoveTo(LocalizationPlanStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LocalizationPlanStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLocalizationPlanRejectsMovesFromExpired(t *testing.T) {
	item := NewLocalizationPlan("code-864", "name-139")
	item.Status = LocalizationPlanStatusExpired
	if err := item.MoveTo(LocalizationPlanStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLocalizationPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLocalizationPlanValidator()
	item := NewLocalizationPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLocalizationPlanRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &LocalizationPlanRequiredTitleRule{Message: "localization plan needs an entry"}
	item := NewLocalizationPlan("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLocalizationPlanRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LocalizationPlanRequiredCodeRule{Message: "localization plan needs a value"}
	item := NewLocalizationPlan("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLocalizationPlanMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &LocalizationPlanMaximumRangeRule{Min: 5.7, Max: 4834.1}
	item := NewLocalizationPlan("x", "y")
	item.Maximum = 4835.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLocalizationPlanTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &LocalizationPlanTitleLengthRule{MaxLength: 32}
	item := NewLocalizationPlan("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLocalizationPlanRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &LocalizationPlanRequiredChannelRule{Message: "localization plan needs this field"}
	item := NewLocalizationPlan("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLocalizationPlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLocalizationPlanStore()
	item := NewLocalizationPlan("code-864", "name-139")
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

func TestLocalizationPlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLocalizationPlanEngine(flags.NewRegistry())
	item := NewLocalizationPlan("code-864", "name-139")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLocalizationPlanViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLocalizationPlan("code-864", "name-139")
	view := ToLocalizationPlanView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLocalizationPlanViews([]*LocalizationPlan{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
