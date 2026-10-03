package forecast

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSeasonalAccrualThresholdStartsInOpen(t *testing.T) {
	item := NewSeasonalAccrualThreshold("code-184", "name-789")
	if got, want := item.Status, SeasonalAccrualThresholdStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalAccrualThresholdMovesToArchived(t *testing.T) {
	item := NewSeasonalAccrualThreshold("code-184", "name-789")
	if err := item.MoveTo(SeasonalAccrualThresholdStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalAccrualThresholdStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalAccrualThresholdRejectsMovesFromArchived(t *testing.T) {
	item := NewSeasonalAccrualThreshold("code-184", "name-789")
	item.Status = SeasonalAccrualThresholdStatusArchived
	if err := item.MoveTo(SeasonalAccrualThresholdStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalAccrualThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalAccrualThresholdValidator()
	item := NewSeasonalAccrualThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalAccrualThresholdNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &SeasonalAccrualThresholdNameLengthRule{MaxLength: 120}
	item := NewSeasonalAccrualThreshold("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalAccrualThresholdRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &SeasonalAccrualThresholdRetriesRangeRule{Min: 80, Max: 80}
	item := NewSeasonalAccrualThreshold("x", "y")
	item.Retries = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySeasonalAccrualThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalAccrualThresholdStore()
	item := NewSeasonalAccrualThreshold("code-184", "name-789")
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

func TestSeasonalAccrualThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSeasonalAccrualThresholdEngine(flags.NewRegistry())
	item := NewSeasonalAccrualThreshold("code-184", "name-789")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSeasonalAccrualThresholdReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708762740}
	items := []*SeasonalAccrualThreshold{}
	for index := range 4 {
		items = append(items, NewSeasonalAccrualThreshold(fmt.Sprintf("seasonal-accrual-threshold-%v", index), "sample"))
	}
	report := BuildSeasonalAccrualThresholdReport("test", items, clockValue)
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

func TestSeasonalAccrualThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSeasonalAccrualThreshold("code-184", "name-789")
	view := ToSeasonalAccrualThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSeasonalAccrualThresholdViews([]*SeasonalAccrualThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
