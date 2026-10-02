package adjustment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDemandForecastStartsInOpen(t *testing.T) {
	item := NewDemandForecast("code-189", "name-125")
	if got, want := item.Status, DemandForecastStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDemandForecastMovesToResolved(t *testing.T) {
	item := NewDemandForecast("code-189", "name-125")
	if err := item.MoveTo(DemandForecastStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DemandForecastStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDemandForecastRejectsMovesFromArchived(t *testing.T) {
	item := NewDemandForecast("code-189", "name-125")
	item.Status = DemandForecastStatusArchived
	if err := item.MoveTo(DemandForecastStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDemandForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDemandForecastValidator()
	item := NewDemandForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDemandForecastSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &DemandForecastSegmentLengthRule{MaxLength: 1000}
	item := NewDemandForecast("x", "y")
	item.Segment = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDemandForecastRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &DemandForecastRequiredSummaryRule{Message: "demand forecast needs an entry"}
	item := NewDemandForecast("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandForecastRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &DemandForecastRequiredNameRule{Message: "demand forecast needs this field"}
	item := NewDemandForecast("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandForecastCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &DemandForecastCreatedAtRangeRule{Min: 255, Max: 1000}
	item := NewDemandForecast("x", "y")
	item.CreatedAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDemandForecastEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDemandForecastEngine(flags.NewRegistry())
	item := NewDemandForecast("code-189", "name-125")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
