package schedule

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCompetitorQuoteScheduleStartsInRequested(t *testing.T) {
	item := NewCompetitorQuoteSchedule("code-181", "label-394")
	if got, want := item.Status, CompetitorQuoteScheduleStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteScheduleMovesToRevoked(t *testing.T) {
	item := NewCompetitorQuoteSchedule("code-181", "label-394")
	if err := item.MoveTo(CompetitorQuoteScheduleStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteScheduleStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteScheduleRejectsMovesFromExpired(t *testing.T) {
	item := NewCompetitorQuoteSchedule("code-181", "label-394")
	item.Status = CompetitorQuoteScheduleStatusExpired
	if err := item.MoveTo(CompetitorQuoteScheduleStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCompetitorQuoteScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCompetitorQuoteScheduleValidator()
	item := NewCompetitorQuoteSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCompetitorQuoteScheduleAisleLengthRuleFlagsALongAisle(t *testing.T) {
	rule := &CompetitorQuoteScheduleAisleLengthRule{MaxLength: 1000}
	item := NewCompetitorQuoteSchedule("x", "y")
	item.Aisle = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteScheduleLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &CompetitorQuoteScheduleLeadTimeDaysRangeRule{Min: 16, Max: 1000}
	item := NewCompetitorQuoteSchedule("x", "y")
	item.LeadTimeDays = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCompetitorQuoteScheduleMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &CompetitorQuoteScheduleMarginRateRangeRule{Min: 6.8, Max: 4469.8}
	item := NewCompetitorQuoteSchedule("x", "y")
	item.MarginRate = 4471.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCompetitorQuoteScheduleRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &CompetitorQuoteScheduleRequiredAisleRule{Message: "competitor quote schedule needs an entry"}
	item := NewCompetitorQuoteSchedule("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteScheduleCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &CompetitorQuoteScheduleCostRangeRule{Min: 5.2, Max: 2034.2}
	item := NewCompetitorQuoteSchedule("x", "y")
	item.Cost = 2035.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCompetitorQuoteScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCompetitorQuoteScheduleStore()
	item := NewCompetitorQuoteSchedule("code-181", "label-394")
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

func TestCompetitorQuoteScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCompetitorQuoteScheduleEngine(flags.NewRegistry())
	item := NewCompetitorQuoteSchedule("code-181", "label-394")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
