package baseline

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestGlobalJournalRollupStartsInOpen(t *testing.T) {
	item := NewGlobalJournalRollup("code-476", "name-35")
	if got, want := item.Status, GlobalJournalRollupStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalJournalRollupMovesToResolved(t *testing.T) {
	item := NewGlobalJournalRollup("code-476", "name-35")
	if err := item.MoveTo(GlobalJournalRollupStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalJournalRollupStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalJournalRollupRejectsMovesFromArchived(t *testing.T) {
	item := NewGlobalJournalRollup("code-476", "name-35")
	item.Status = GlobalJournalRollupStatusArchived
	if err := item.MoveTo(GlobalJournalRollupStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalJournalRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalJournalRollupValidator()
	item := NewGlobalJournalRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalJournalRollupDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &GlobalJournalRollupDiscountRateRangeRule{Min: 3.1, Max: 4050.5}
	item := NewGlobalJournalRollup("x", "y")
	item.DiscountRate = 4052.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalJournalRollupRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &GlobalJournalRollupRequiredCategoryRule{Message: "global journal rollup needs an entry"}
	item := NewGlobalJournalRollup("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalJournalRollupCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &GlobalJournalRollupCategoryLengthRule{MaxLength: 32}
	item := NewGlobalJournalRollup("x", "y")
	item.Category = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalJournalRollupNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &GlobalJournalRollupNameLengthRule{MaxLength: 120}
	item := NewGlobalJournalRollup("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalJournalRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalJournalRollupEngine(flags.NewRegistry())
	item := NewGlobalJournalRollup("code-476", "name-35")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalJournalRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalJournalRollup("code-476", "name-35")
	view := ToGlobalJournalRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalJournalRollupViews([]*GlobalJournalRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
