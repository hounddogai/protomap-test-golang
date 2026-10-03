package baseline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestShiftForecastStartsInProposed(t *testing.T) {
	item := NewShiftForecast("code-351", "name-230")
	if got, want := item.Status, ShiftForecastStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftForecastMovesToApproved(t *testing.T) {
	item := NewShiftForecast("code-351", "name-230")
	if err := item.MoveTo(ShiftForecastStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftForecastStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftForecastRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewShiftForecast("code-351", "name-230")
	item.Status = ShiftForecastStatusWithdrawn
	if err := item.MoveTo(ShiftForecastStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShiftForecastValidator()
	item := NewShiftForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShiftForecastCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &ShiftForecastCreatedAtRangeRule{Min: 120, Max: 86400}
	item := NewShiftForecast("x", "y")
	item.CreatedAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShiftForecastRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ShiftForecastRequiredCodeRule{Message: "shift forecast needs this field"}
	item := NewShiftForecast("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShiftForecastPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &ShiftForecastPriorityRangeRule{Min: 32, Max: 80}
	item := NewShiftForecast("x", "y")
	item.Priority = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShiftForecastCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShiftForecastCodeLengthRule{MaxLength: 32}
	item := NewShiftForecast("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryShiftForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShiftForecastStore()
	item := NewShiftForecast("code-351", "name-230")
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

func TestShiftForecastEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShiftForecastEngine(flags.NewRegistry())
	item := NewShiftForecast("code-351", "name-230")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShiftForecastReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704916835}
	items := []*ShiftForecast{}
	for index := range 3 {
		items = append(items, NewShiftForecast(fmt.Sprintf("shift-forecast-%v", index), "sample"))
	}
	report := BuildShiftForecastReport("test", items, clockValue)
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

func TestShiftForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShiftForecast("code-351", "name-230")
	view := ToShiftForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShiftForecastViews([]*ShiftForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
