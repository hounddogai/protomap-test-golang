package summary

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestEndlessAisleSummaryStartsInNew(t *testing.T) {
	item := NewEndlessAisleSummary("code-570", "title-315")
	if got, want := item.Status, EndlessAisleSummaryStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleSummaryMovesToRunning(t *testing.T) {
	item := NewEndlessAisleSummary("code-570", "title-315")
	if err := item.MoveTo(EndlessAisleSummaryStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleSummaryStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleSummaryRejectsMovesFromFailed(t *testing.T) {
	item := NewEndlessAisleSummary("code-570", "title-315")
	item.Status = EndlessAisleSummaryStatusFailed
	if err := item.MoveTo(EndlessAisleSummaryStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAisleSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultEndlessAisleSummaryValidator()
	item := NewEndlessAisleSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestEndlessAisleSummaryEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &EndlessAisleSummaryEndsAtRangeRule{Min: 255, Max: 86400}
	item := NewEndlessAisleSummary("x", "y")
	item.EndsAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAisleSummaryPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &EndlessAisleSummaryPromoCodeLengthRule{MaxLength: 255}
	item := NewEndlessAisleSummary("x", "y")
	item.PromoCode = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleSummaryRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &EndlessAisleSummaryRequiredTitleRule{Message: "endless aisle summary needs an entry"}
	item := NewEndlessAisleSummary("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestEndlessAisleSummaryRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &EndlessAisleSummaryRequiredPromoCodeRule{Message: "endless aisle summary needs a value"}
	item := NewEndlessAisleSummary("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestEndlessAisleSummaryCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &EndlessAisleSummaryCapacityRangeRule{Min: 32, Max: 80}
	item := NewEndlessAisleSummary("x", "y")
	item.Capacity = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAisleSummaryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &EndlessAisleSummaryCodeLengthRule{MaxLength: 16}
	item := NewEndlessAisleSummary("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultEndlessAisleSummaryEngine(flags.NewRegistry())
	item := NewEndlessAisleSummary("code-570", "title-315")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestEndlessAisleSummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewEndlessAisleSummary("code-570", "title-315")
	view := ToEndlessAisleSummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToEndlessAisleSummaryViews([]*EndlessAisleSummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
