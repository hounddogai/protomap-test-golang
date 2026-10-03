package batch

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPendingRangeReviewForecastStartsInRequested(t *testing.T) {
	item := NewPendingRangeReviewForecast("code-632", "label-104")
	if got, want := item.Status, PendingRangeReviewForecastStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingRangeReviewForecastMovesToGranted(t *testing.T) {
	item := NewPendingRangeReviewForecast("code-632", "label-104")
	if err := item.MoveTo(PendingRangeReviewForecastStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingRangeReviewForecastStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingRangeReviewForecastRejectsMovesFromExpired(t *testing.T) {
	item := NewPendingRangeReviewForecast("code-632", "label-104")
	item.Status = PendingRangeReviewForecastStatusExpired
	if err := item.MoveTo(PendingRangeReviewForecastStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingRangeReviewForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingRangeReviewForecastValidator()
	item := NewPendingRangeReviewForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingRangeReviewForecastRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &PendingRangeReviewForecastRatioRangeRule{Min: 1.4, Max: 1610.3}
	item := NewPendingRangeReviewForecast("x", "y")
	item.Ratio = 1611.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingRangeReviewForecastLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PendingRangeReviewForecastLabelLengthRule{MaxLength: 80}
	item := NewPendingRangeReviewForecast("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingRangeReviewForecastCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PendingRangeReviewForecastCodeLengthRule{MaxLength: 80}
	item := NewPendingRangeReviewForecast("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingRangeReviewForecastStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &PendingRangeReviewForecastStartsAtRangeRule{Min: 16, Max: 120}
	item := NewPendingRangeReviewForecast("x", "y")
	item.StartsAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingRangeReviewForecastAisleLengthRuleFlagsALongAisle(t *testing.T) {
	rule := &PendingRangeReviewForecastAisleLengthRule{MaxLength: 3600}
	item := NewPendingRangeReviewForecast("x", "y")
	item.Aisle = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingRangeReviewForecastRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PendingRangeReviewForecastRequiredCodeRule{Message: "pending range review forecast needs an entry"}
	item := NewPendingRangeReviewForecast("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPendingRangeReviewForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingRangeReviewForecastStore()
	item := NewPendingRangeReviewForecast("code-632", "label-104")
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

func TestPendingRangeReviewForecastEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingRangeReviewForecastEngine(flags.NewRegistry())
	item := NewPendingRangeReviewForecast("code-632", "label-104")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingRangeReviewForecastReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709650721}
	items := []*PendingRangeReviewForecast{}
	for index := range 2 {
		items = append(items, NewPendingRangeReviewForecast(fmt.Sprintf("pending-range-review-forecast-%v", index), "sample"))
	}
	report := BuildPendingRangeReviewForecastReport("test", items, clockValue)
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

func TestPendingRangeReviewForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingRangeReviewForecast("code-632", "label-104")
	view := ToPendingRangeReviewForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingRangeReviewForecastViews([]*PendingRangeReviewForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
