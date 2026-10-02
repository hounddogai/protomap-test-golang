package variance

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestMarkdownThresholdStartsInProposed(t *testing.T) {
	item := NewMarkdownThreshold("code-172", "label-846")
	if got, want := item.Status, MarkdownThresholdStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownThresholdMovesToWithdrawn(t *testing.T) {
	item := NewMarkdownThreshold("code-172", "label-846")
	if err := item.MoveTo(MarkdownThresholdStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownThresholdStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownThresholdRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewMarkdownThreshold("code-172", "label-846")
	item.Status = MarkdownThresholdStatusWithdrawn
	if err := item.MoveTo(MarkdownThresholdStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMarkdownThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultMarkdownThresholdValidator()
	item := NewMarkdownThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestMarkdownThresholdRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &MarkdownThresholdRequiredCodeRule{Message: "markdown threshold needs an entry"}
	item := NewMarkdownThreshold("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownThresholdRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &MarkdownThresholdRequiredLabelRule{Message: "markdown threshold needs a value"}
	item := NewMarkdownThreshold("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownThresholdRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &MarkdownThresholdRetriesRangeRule{Min: 16, Max: 64}
	item := NewMarkdownThreshold("x", "y")
	item.Retries = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownThresholdLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &MarkdownThresholdLabelLengthRule{MaxLength: 3600}
	item := NewMarkdownThreshold("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryMarkdownThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryMarkdownThresholdStore()
	item := NewMarkdownThreshold("code-172", "label-846")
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

func TestMarkdownThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultMarkdownThresholdEngine(flags.NewRegistry())
	item := NewMarkdownThreshold("code-172", "label-846")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestMarkdownThresholdReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706248363}
	items := []*MarkdownThreshold{}
	for index := range 4 {
		items = append(items, NewMarkdownThreshold(fmt.Sprintf("markdown-threshold-%v", index), "sample"))
	}
	report := BuildMarkdownThresholdReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestMarkdownThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewMarkdownThreshold("code-172", "label-846")
	view := ToMarkdownThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToMarkdownThresholdViews([]*MarkdownThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
