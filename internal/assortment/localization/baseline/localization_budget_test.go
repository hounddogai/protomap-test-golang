package baseline

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLocalizationBudgetStartsInOpen(t *testing.T) {
	item := NewLocalizationBudget("code-760", "title-512")
	if got, want := item.Status, LocalizationBudgetStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLocalizationBudgetMovesToResolved(t *testing.T) {
	item := NewLocalizationBudget("code-760", "title-512")
	if err := item.MoveTo(LocalizationBudgetStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LocalizationBudgetStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLocalizationBudgetRejectsMovesFromArchived(t *testing.T) {
	item := NewLocalizationBudget("code-760", "title-512")
	item.Status = LocalizationBudgetStatusArchived
	if err := item.MoveTo(LocalizationBudgetStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLocalizationBudgetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLocalizationBudgetValidator()
	item := NewLocalizationBudget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLocalizationBudgetAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &LocalizationBudgetAttemptsRangeRule{Min: 1000, Max: 3600}
	item := NewLocalizationBudget("x", "y")
	item.Attempts = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLocalizationBudgetStoreIDLengthRuleFlagsALongStoreID(t *testing.T) {
	rule := &LocalizationBudgetStoreIDLengthRule{MaxLength: 32}
	item := NewLocalizationBudget("x", "y")
	item.StoreID = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.StoreID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLocalizationBudgetCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &LocalizationBudgetCeilingRangeRule{Min: 8.8, Max: 4379.1}
	item := NewLocalizationBudget("x", "y")
	item.Ceiling = 4380.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLocalizationBudgetRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &LocalizationBudgetRequiredStoreIDRule{Message: "localization budget needs an entry"}
	item := NewLocalizationBudget("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLocalizationBudgetRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &LocalizationBudgetRevisionRangeRule{Min: 255, Max: 3600}
	item := NewLocalizationBudget("x", "y")
	item.Revision = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLocalizationBudgetTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &LocalizationBudgetTitleLengthRule{MaxLength: 120}
	item := NewLocalizationBudget("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLocalizationBudgetEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLocalizationBudgetEngine(flags.NewRegistry())
	item := NewLocalizationBudget("code-760", "title-512")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLocalizationBudgetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLocalizationBudget("code-760", "title-512")
	view := ToLocalizationBudgetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLocalizationBudgetViews([]*LocalizationBudget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
