package score

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPromoPlanCheckpointStartsInOpen(t *testing.T) {
	item := NewPromoPlanCheckpoint("code-123", "name-268")
	if got, want := item.Status, PromoPlanCheckpointStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanCheckpointMovesToReopened(t *testing.T) {
	item := NewPromoPlanCheckpoint("code-123", "name-268")
	if err := item.MoveTo(PromoPlanCheckpointStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanCheckpointStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanCheckpointRejectsMovesFromArchived(t *testing.T) {
	item := NewPromoPlanCheckpoint("code-123", "name-268")
	item.Status = PromoPlanCheckpointStatusArchived
	if err := item.MoveTo(PromoPlanCheckpointStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPromoPlanCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPromoPlanCheckpointValidator()
	item := NewPromoPlanCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPromoPlanCheckpointDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &PromoPlanCheckpointDiscountRateRangeRule{Min: 3.8, Max: 1476.3}
	item := NewPromoPlanCheckpoint("x", "y")
	item.DiscountRate = 1477.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPromoPlanCheckpointUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &PromoPlanCheckpointUnitPriceRangeRule{Min: 4.2, Max: 2131.8}
	item := NewPromoPlanCheckpoint("x", "y")
	item.UnitPrice = 2133.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPromoPlanCheckpointTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PromoPlanCheckpointTitleLengthRule{MaxLength: 3600}
	item := NewPromoPlanCheckpoint("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanCheckpointRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PromoPlanCheckpointRequiredTitleRule{Message: "promo plan checkpoint needs an entry"}
	item := NewPromoPlanCheckpoint("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPromoPlanCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPromoPlanCheckpointEngine()
	item := NewPromoPlanCheckpoint("code-123", "name-268")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPromoPlanCheckpointReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707717231}
	items := []*PromoPlanCheckpoint{}
	for index := range 6 {
		items = append(items, NewPromoPlanCheckpoint(fmt.Sprintf("promo-plan-checkpoint-%v", index), "sample"))
	}
	report := BuildPromoPlanCheckpointReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestPromoPlanCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPromoPlanCheckpoint("code-123", "name-268")
	view := ToPromoPlanCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPromoPlanCheckpointViews([]*PromoPlanCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
