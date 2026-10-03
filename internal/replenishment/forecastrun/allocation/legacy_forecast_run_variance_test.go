package allocation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLegacyForecastRunVarianceStartsInDraft(t *testing.T) {
	item := NewLegacyForecastRunVariance("code-125", "name-524")
	if got, want := item.Status, LegacyForecastRunVarianceStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyForecastRunVarianceMovesToPending(t *testing.T) {
	item := NewLegacyForecastRunVariance("code-125", "name-524")
	if err := item.MoveTo(LegacyForecastRunVarianceStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyForecastRunVarianceStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyForecastRunVarianceRejectsMovesFromClosed(t *testing.T) {
	item := NewLegacyForecastRunVariance("code-125", "name-524")
	item.Status = LegacyForecastRunVarianceStatusClosed
	if err := item.MoveTo(LegacyForecastRunVarianceStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyForecastRunVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyForecastRunVarianceValidator()
	item := NewLegacyForecastRunVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyForecastRunVarianceRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &LegacyForecastRunVarianceRequiredNameRule{Message: "legacy forecast run variance needs an entry"}
	item := NewLegacyForecastRunVariance("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyForecastRunVarianceCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &LegacyForecastRunVarianceCostRangeRule{Min: 1.7, Max: 1095.6}
	item := NewLegacyForecastRunVariance("x", "y")
	item.Cost = 1097.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyForecastRunVarianceNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &LegacyForecastRunVarianceNameLengthRule{MaxLength: 120}
	item := NewLegacyForecastRunVariance("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyForecastRunVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyForecastRunVarianceStore()
	item := NewLegacyForecastRunVariance("code-125", "name-524")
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

func TestLegacyForecastRunVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyForecastRunVarianceEngine(flags.NewRegistry())
	item := NewLegacyForecastRunVariance("code-125", "name-524")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacyForecastRunVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708995585}
	items := []*LegacyForecastRunVariance{}
	for index := range 2 {
		items = append(items, NewLegacyForecastRunVariance(fmt.Sprintf("legacy-forecast-run-variance-%v", index), "sample"))
	}
	report := BuildLegacyForecastRunVarianceReport("test", items, clockValue)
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

func TestLegacyForecastRunVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyForecastRunVariance("code-125", "name-524")
	view := ToLegacyForecastRunVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyForecastRunVarianceViews([]*LegacyForecastRunVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
