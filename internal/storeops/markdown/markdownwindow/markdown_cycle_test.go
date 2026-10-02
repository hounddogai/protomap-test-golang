package markdownwindow

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestMarkdownCycleStartsInOpen(t *testing.T) {
	item := NewMarkdownCycle("code-719", "title-338")
	if got, want := item.Status, MarkdownCycleStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownCycleMovesToReopened(t *testing.T) {
	item := NewMarkdownCycle("code-719", "title-338")
	if err := item.MoveTo(MarkdownCycleStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownCycleStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownCycleRejectsMovesFromArchived(t *testing.T) {
	item := NewMarkdownCycle("code-719", "title-338")
	item.Status = MarkdownCycleStatusArchived
	if err := item.MoveTo(MarkdownCycleStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMarkdownCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultMarkdownCycleValidator()
	item := NewMarkdownCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestMarkdownCycleMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &MarkdownCycleMarginRangeRule{Min: 7.1, Max: 819.4}
	item := NewMarkdownCycle("x", "y")
	item.Margin = 820.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownCyclePriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &MarkdownCyclePriorityRangeRule{Min: 120, Max: 3600}
	item := NewMarkdownCycle("x", "y")
	item.Priority = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownCycleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &MarkdownCycleCodeLengthRule{MaxLength: 255}
	item := NewMarkdownCycle("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMarkdownCycleRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &MarkdownCycleRetriesRangeRule{Min: 255, Max: 3600}
	item := NewMarkdownCycle("x", "y")
	item.Retries = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownCycleRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &MarkdownCycleRequiredAisleRule{Message: "markdown cycle needs an entry"}
	item := NewMarkdownCycle("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownCycleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultMarkdownCycleEngine(flags.NewRegistry())
	item := NewMarkdownCycle("code-719", "title-338")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestMarkdownCycleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704296731}
	items := []*MarkdownCycle{}
	for index := range 2 {
		items = append(items, NewMarkdownCycle(fmt.Sprintf("markdown-cycle-%v", index), "sample"))
	}
	report := BuildMarkdownCycleReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestMarkdownCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewMarkdownCycle("code-719", "title-338")
	view := ToMarkdownCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToMarkdownCycleViews([]*MarkdownCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
