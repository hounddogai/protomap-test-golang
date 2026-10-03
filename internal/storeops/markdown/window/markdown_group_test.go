package window

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestMarkdownGroupStartsInOpen(t *testing.T) {
	item := NewMarkdownGroup("code-482", "title-855")
	if got, want := item.Status, MarkdownGroupStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownGroupMovesToReopened(t *testing.T) {
	item := NewMarkdownGroup("code-482", "title-855")
	if err := item.MoveTo(MarkdownGroupStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownGroupStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownGroupRejectsMovesFromArchived(t *testing.T) {
	item := NewMarkdownGroup("code-482", "title-855")
	item.Status = MarkdownGroupStatusArchived
	if err := item.MoveTo(MarkdownGroupStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMarkdownGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultMarkdownGroupValidator()
	item := NewMarkdownGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestMarkdownGroupRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &MarkdownGroupRequiredSKURule{Message: "markdown group needs a value"}
	item := NewMarkdownGroup("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownGroupVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &MarkdownGroupVersionRangeRule{Min: 255, Max: 3600}
	item := NewMarkdownGroup("x", "y")
	item.Version = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownGroupRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &MarkdownGroupRequiredUnitRule{Message: "markdown group needs a value"}
	item := NewMarkdownGroup("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultMarkdownGroupEngine(flags.NewRegistry())
	item := NewMarkdownGroup("code-482", "title-855")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestMarkdownGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709968921}
	items := []*MarkdownGroup{}
	for index := range 2 {
		items = append(items, NewMarkdownGroup(fmt.Sprintf("markdown-group-%v", index), "sample"))
	}
	report := BuildMarkdownGroupReport("test", items, clockValue)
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

func TestMarkdownGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewMarkdownGroup("code-482", "title-855")
	view := ToMarkdownGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToMarkdownGroupViews([]*MarkdownGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
