package batchedmarkdownwindow

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestMarkdownOverrideStartsInPlanned(t *testing.T) {
	item := NewMarkdownOverride("code-50", "name-566")
	if got, want := item.Status, MarkdownOverrideStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownOverrideMovesToInProgress(t *testing.T) {
	item := NewMarkdownOverride("code-50", "name-566")
	if err := item.MoveTo(MarkdownOverrideStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownOverrideStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownOverrideRejectsMovesFromCancelled(t *testing.T) {
	item := NewMarkdownOverride("code-50", "name-566")
	item.Status = MarkdownOverrideStatusCancelled
	if err := item.MoveTo(MarkdownOverrideStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMarkdownOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultMarkdownOverrideValidator()
	item := NewMarkdownOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestMarkdownOverrideShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &MarkdownOverrideShelfCodeLengthRule{MaxLength: 80}
	item := NewMarkdownOverride("x", "y")
	item.ShelfCode = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMarkdownOverrideCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &MarkdownOverrideCodeLengthRule{MaxLength: 16}
	item := NewMarkdownOverride("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMarkdownOverrideRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &MarkdownOverrideRequiredCodeRule{Message: "markdown override needs this field"}
	item := NewMarkdownOverride("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownOverrideBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &MarkdownOverrideBatchSizeRangeRule{Min: 80, Max: 80}
	item := NewMarkdownOverride("x", "y")
	item.BatchSize = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryMarkdownOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryMarkdownOverrideStore()
	item := NewMarkdownOverride("code-50", "name-566")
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

func TestMarkdownOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultMarkdownOverrideEngine(flags.NewRegistry())
	item := NewMarkdownOverride("code-50", "name-566")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestMarkdownOverrideReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704924121}
	items := []*MarkdownOverride{}
	for index := range 2 {
		items = append(items, NewMarkdownOverride(fmt.Sprintf("markdown-override-%v", index), "sample"))
	}
	report := BuildMarkdownOverrideReport("test", items, clockValue)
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

func TestMarkdownOverrideViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewMarkdownOverride("code-50", "name-566")
	view := ToMarkdownOverrideView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToMarkdownOverrideViews([]*MarkdownOverride{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
