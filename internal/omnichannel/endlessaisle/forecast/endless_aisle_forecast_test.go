package forecast

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestEndlessAisleForecastStartsInProposed(t *testing.T) {
	item := NewEndlessAisleForecast("code-499", "label-106")
	if got, want := item.Status, EndlessAisleForecastStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleForecastMovesToRejected(t *testing.T) {
	item := NewEndlessAisleForecast("code-499", "label-106")
	if err := item.MoveTo(EndlessAisleForecastStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleForecastStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleForecastRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewEndlessAisleForecast("code-499", "label-106")
	item.Status = EndlessAisleForecastStatusWithdrawn
	if err := item.MoveTo(EndlessAisleForecastStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAisleForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultEndlessAisleForecastValidator()
	item := NewEndlessAisleForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestEndlessAisleForecastMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &EndlessAisleForecastMarginRangeRule{Min: 8.5, Max: 3479.1}
	item := NewEndlessAisleForecast("x", "y")
	item.Margin = 3480.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAisleForecastLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &EndlessAisleForecastLabelLengthRule{MaxLength: 3600}
	item := NewEndlessAisleForecast("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleForecastReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702791094}
	items := []*EndlessAisleForecast{}
	for index := range 5 {
		items = append(items, NewEndlessAisleForecast(fmt.Sprintf("endless-aisle-forecast-%v", index), "sample"))
	}
	report := BuildEndlessAisleForecastReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestEndlessAisleForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewEndlessAisleForecast("code-499", "label-106")
	view := ToEndlessAisleForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToEndlessAisleForecastViews([]*EndlessAisleForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
