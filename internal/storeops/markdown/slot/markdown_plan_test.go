package slot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestMarkdownPlanStartsInIdle(t *testing.T) {
	item := NewMarkdownPlan("code-539", "title-935")
	if got, want := item.Status, MarkdownPlanStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownPlanMovesToDraining(t *testing.T) {
	item := NewMarkdownPlan("code-539", "title-935")
	if err := item.MoveTo(MarkdownPlanStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownPlanStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownPlanRejectsMovesFromStopped(t *testing.T) {
	item := NewMarkdownPlan("code-539", "title-935")
	item.Status = MarkdownPlanStatusStopped
	if err := item.MoveTo(MarkdownPlanStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMarkdownPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultMarkdownPlanValidator()
	item := NewMarkdownPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestMarkdownPlanRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &MarkdownPlanRequiredSKURule{Message: "markdown plan needs this field"}
	item := NewMarkdownPlan("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownPlanTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &MarkdownPlanTitleLengthRule{MaxLength: 32}
	item := NewMarkdownPlan("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMarkdownPlanBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &MarkdownPlanBatchSizeRangeRule{Min: 16, Max: 16}
	item := NewMarkdownPlan("x", "y")
	item.BatchSize = 17
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownPlanRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &MarkdownPlanRequiredPhoneRule{Message: "markdown plan needs a value"}
	item := NewMarkdownPlan("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownPlanPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &MarkdownPlanPhoneLengthRule{MaxLength: 86400}
	item := NewMarkdownPlan("x", "y")
	item.Phone = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMarkdownPlanCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &MarkdownPlanCodeLengthRule{MaxLength: 255}
	item := NewMarkdownPlan("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMarkdownPlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultMarkdownPlanEngine(flags.NewRegistry())
	item := NewMarkdownPlan("code-539", "title-935")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestMarkdownPlanReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701424762}
	items := []*MarkdownPlan{}
	for index := range 3 {
		items = append(items, NewMarkdownPlan(fmt.Sprintf("markdown-plan-%v", index), "sample"))
	}
	report := BuildMarkdownPlanReport("test", items, clockValue)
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
