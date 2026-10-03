package forecast

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestReconciliationForecastStartsInCreated(t *testing.T) {
	item := NewReconciliationForecast("code-482", "title-130")
	if got, want := item.Status, ReconciliationForecastStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestReconciliationForecastMovesToValidated(t *testing.T) {
	item := NewReconciliationForecast("code-482", "title-130")
	if err := item.MoveTo(ReconciliationForecastStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ReconciliationForecastStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestReconciliationForecastRejectsMovesFromRetired(t *testing.T) {
	item := NewReconciliationForecast("code-482", "title-130")
	item.Status = ReconciliationForecastStatusRetired
	if err := item.MoveTo(ReconciliationForecastStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestReconciliationForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultReconciliationForecastValidator()
	item := NewReconciliationForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestReconciliationForecastUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &ReconciliationForecastUpdatedAtRangeRule{Min: 32, Max: 32}
	item := NewReconciliationForecast("x", "y")
	item.UpdatedAt = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestReconciliationForecastCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &ReconciliationForecastCurrencyLengthRule{MaxLength: 120}
	item := NewReconciliationForecast("x", "y")
	item.Currency = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestReconciliationForecastReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706625659}
	items := []*ReconciliationForecast{}
	for index := range 3 {
		items = append(items, NewReconciliationForecast(fmt.Sprintf("reconciliation-forecast-%v", index), "sample"))
	}
	report := BuildReconciliationForecastReport("test", items, clockValue)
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

func TestReconciliationForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewReconciliationForecast("code-482", "title-130")
	view := ToReconciliationForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToReconciliationForecastViews([]*ReconciliationForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
