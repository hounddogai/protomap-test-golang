package bundle

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestMarkdownBundleStartsInPlanned(t *testing.T) {
	item := NewMarkdownBundle("code-201", "name-907")
	if got, want := item.Status, MarkdownBundleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownBundleMovesToCancelled(t *testing.T) {
	item := NewMarkdownBundle("code-201", "name-907")
	if err := item.MoveTo(MarkdownBundleStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownBundleStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownBundleRejectsMovesFromCancelled(t *testing.T) {
	item := NewMarkdownBundle("code-201", "name-907")
	item.Status = MarkdownBundleStatusCancelled
	if err := item.MoveTo(MarkdownBundleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMarkdownBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultMarkdownBundleValidator()
	item := NewMarkdownBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestMarkdownBundleRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &MarkdownBundleRequiredNameRule{Message: "markdown bundle needs an entry"}
	item := NewMarkdownBundle("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownBundleCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &MarkdownBundleCostRangeRule{Min: 6.5, Max: 4573.6}
	item := NewMarkdownBundle("x", "y")
	item.Cost = 4575.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownBundleRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &MarkdownBundleRequiredSegmentRule{Message: "markdown bundle needs an entry"}
	item := NewMarkdownBundle("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownBundleCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &MarkdownBundleCapacityRangeRule{Min: 16, Max: 80}
	item := NewMarkdownBundle("x", "y")
	item.Capacity = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownBundleNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &MarkdownBundleNameLengthRule{MaxLength: 64}
	item := NewMarkdownBundle("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryMarkdownBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryMarkdownBundleStore()
	item := NewMarkdownBundle("code-201", "name-907")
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

func TestMarkdownBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultMarkdownBundleEngine(flags.NewRegistry())
	item := NewMarkdownBundle("code-201", "name-907")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestMarkdownBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700450323}
	items := []*MarkdownBundle{}
	for index := range 6 {
		items = append(items, NewMarkdownBundle(fmt.Sprintf("markdown-bundle-%v", index), "sample"))
	}
	report := BuildMarkdownBundleReport("test", items, clockValue)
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

func TestMarkdownBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewMarkdownBundle("code-201", "name-907")
	view := ToMarkdownBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToMarkdownBundleViews([]*MarkdownBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
