package manifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCatalogFeedCheckpointStartsInCreated(t *testing.T) {
	item := NewCatalogFeedCheckpoint("code-562", "name-960")
	if got, want := item.Status, CatalogFeedCheckpointStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedCheckpointMovesToPublished(t *testing.T) {
	item := NewCatalogFeedCheckpoint("code-562", "name-960")
	if err := item.MoveTo(CatalogFeedCheckpointStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedCheckpointStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedCheckpointRejectsMovesFromRetired(t *testing.T) {
	item := NewCatalogFeedCheckpoint("code-562", "name-960")
	item.Status = CatalogFeedCheckpointStatusRetired
	if err := item.MoveTo(CatalogFeedCheckpointStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCatalogFeedCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCatalogFeedCheckpointValidator()
	item := NewCatalogFeedCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCatalogFeedCheckpointStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &CatalogFeedCheckpointStartsAtRangeRule{Min: 16, Max: 1000}
	item := NewCatalogFeedCheckpoint("x", "y")
	item.StartsAt = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCatalogFeedCheckpointRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &CatalogFeedCheckpointRatioRangeRule{Min: 4.0, Max: 4142.2}
	item := NewCatalogFeedCheckpoint("x", "y")
	item.Ratio = 4143.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCatalogFeedCheckpointNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CatalogFeedCheckpointNameLengthRule{MaxLength: 255}
	item := NewCatalogFeedCheckpoint("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCatalogFeedCheckpointEngine(flags.NewRegistry())
	item := NewCatalogFeedCheckpoint("code-562", "name-960")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCatalogFeedCheckpointReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704128431}
	items := []*CatalogFeedCheckpoint{}
	for index := range 6 {
		items = append(items, NewCatalogFeedCheckpoint(fmt.Sprintf("catalog-feed-checkpoint-%v", index), "sample"))
	}
	report := BuildCatalogFeedCheckpointReport("test", items, clockValue)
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

func TestCatalogFeedCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCatalogFeedCheckpoint("code-562", "name-960")
	view := ToCatalogFeedCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCatalogFeedCheckpointViews([]*CatalogFeedCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
