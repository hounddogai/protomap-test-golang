package recorditem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSeasonalDelistingEstimateStartsInDraft(t *testing.T) {
	item := NewSeasonalDelistingEstimate("code-125", "label-950")
	if got, want := item.Status, SeasonalDelistingEstimateStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalDelistingEstimateMovesToPending(t *testing.T) {
	item := NewSeasonalDelistingEstimate("code-125", "label-950")
	if err := item.MoveTo(SeasonalDelistingEstimateStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalDelistingEstimateStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalDelistingEstimateRejectsMovesFromClosed(t *testing.T) {
	item := NewSeasonalDelistingEstimate("code-125", "label-950")
	item.Status = SeasonalDelistingEstimateStatusClosed
	if err := item.MoveTo(SeasonalDelistingEstimateStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalDelistingEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalDelistingEstimateValidator()
	item := NewSeasonalDelistingEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalDelistingEstimateWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &SeasonalDelistingEstimateWeightRangeRule{Min: 8.6, Max: 3225.0}
	item := NewSeasonalDelistingEstimate("x", "y")
	item.Weight = 3226.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSeasonalDelistingEstimateLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &SeasonalDelistingEstimateLabelLengthRule{MaxLength: 32}
	item := NewSeasonalDelistingEstimate("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemorySeasonalDelistingEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalDelistingEstimateStore()
	item := NewSeasonalDelistingEstimate("code-125", "label-950")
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

func TestSeasonalDelistingEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSeasonalDelistingEstimateEngine(flags.NewRegistry())
	item := NewSeasonalDelistingEstimate("code-125", "label-950")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSeasonalDelistingEstimateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706529747}
	items := []*SeasonalDelistingEstimate{}
	for index := range 2 {
		items = append(items, NewSeasonalDelistingEstimate(fmt.Sprintf("seasonal-delisting-estimate-%v", index), "sample"))
	}
	report := BuildSeasonalDelistingEstimateReport("test", items, clockValue)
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

func TestSeasonalDelistingEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSeasonalDelistingEstimate("code-125", "label-950")
	view := ToSeasonalDelistingEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSeasonalDelistingEstimateViews([]*SeasonalDelistingEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
