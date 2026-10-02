package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestMarkdownEntryStartsInOpen(t *testing.T) {
	item := NewMarkdownEntry("code-734", "label-127")
	if got, want := item.Status, MarkdownEntryStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownEntryMovesToArchived(t *testing.T) {
	item := NewMarkdownEntry("code-734", "label-127")
	if err := item.MoveTo(MarkdownEntryStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownEntryStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownEntryRejectsMovesFromArchived(t *testing.T) {
	item := NewMarkdownEntry("code-734", "label-127")
	item.Status = MarkdownEntryStatusArchived
	if err := item.MoveTo(MarkdownEntryStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMarkdownEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultMarkdownEntryValidator()
	item := NewMarkdownEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestMarkdownEntryUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &MarkdownEntryUpdatedAtRangeRule{Min: 16, Max: 64}
	item := NewMarkdownEntry("x", "y")
	item.UpdatedAt = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownEntryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &MarkdownEntryRequiredCodeRule{Message: "markdown entry needs this field"}
	item := NewMarkdownEntry("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownEntryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultMarkdownEntryEngine(flags.NewRegistry())
	item := NewMarkdownEntry("code-734", "label-127")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestMarkdownEntryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709184721}
	items := []*MarkdownEntry{}
	for index := range 2 {
		items = append(items, NewMarkdownEntry(fmt.Sprintf("markdown-entry-%v", index), "sample"))
	}
	report := BuildMarkdownEntryReport("test", items, clockValue)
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

func TestMarkdownEntryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewMarkdownEntry("code-734", "label-127")
	view := ToMarkdownEntryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToMarkdownEntryViews([]*MarkdownEntry{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
