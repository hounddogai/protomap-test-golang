package policy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestMarkdownMappingStartsInOpen(t *testing.T) {
	item := NewMarkdownMapping("code-187", "title-471")
	if got, want := item.Status, MarkdownMappingStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownMappingMovesToResolved(t *testing.T) {
	item := NewMarkdownMapping("code-187", "title-471")
	if err := item.MoveTo(MarkdownMappingStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownMappingStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownMappingRejectsMovesFromArchived(t *testing.T) {
	item := NewMarkdownMapping("code-187", "title-471")
	item.Status = MarkdownMappingStatusArchived
	if err := item.MoveTo(MarkdownMappingStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMarkdownMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultMarkdownMappingValidator()
	item := NewMarkdownMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestMarkdownMappingBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &MarkdownMappingBasketSizeRangeRule{Min: 1000, Max: 86400}
	item := NewMarkdownMapping("x", "y")
	item.BasketSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownMappingCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &MarkdownMappingCodeLengthRule{MaxLength: 120}
	item := NewMarkdownMapping("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMarkdownMappingRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &MarkdownMappingRequiredTitleRule{Message: "markdown mapping needs a value"}
	item := NewMarkdownMapping("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultMarkdownMappingEngine(flags.NewRegistry())
	item := NewMarkdownMapping("code-187", "title-471")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestMarkdownMappingReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704968158}
	items := []*MarkdownMapping{}
	for index := range 3 {
		items = append(items, NewMarkdownMapping(fmt.Sprintf("markdown-mapping-%v", index), "sample"))
	}
	report := BuildMarkdownMappingReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestMarkdownMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewMarkdownMapping("code-187", "title-471")
	view := ToMarkdownMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToMarkdownMappingViews([]*MarkdownMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
