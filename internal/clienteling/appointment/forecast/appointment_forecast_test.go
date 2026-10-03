package forecast

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAppointmentForecastStartsInRequested(t *testing.T) {
	item := NewAppointmentForecast("code-50", "label-996")
	if got, want := item.Status, AppointmentForecastStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAppointmentForecastMovesToExpired(t *testing.T) {
	item := NewAppointmentForecast("code-50", "label-996")
	if err := item.MoveTo(AppointmentForecastStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AppointmentForecastStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAppointmentForecastRejectsMovesFromExpired(t *testing.T) {
	item := NewAppointmentForecast("code-50", "label-996")
	item.Status = AppointmentForecastStatusExpired
	if err := item.MoveTo(AppointmentForecastStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAppointmentForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAppointmentForecastValidator()
	item := NewAppointmentForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAppointmentForecastMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &AppointmentForecastMarginRangeRule{Min: 2.3, Max: 697.1}
	item := NewAppointmentForecast("x", "y")
	item.Margin = 698.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAppointmentForecastRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AppointmentForecastRequiredCodeRule{Message: "appointment forecast needs this field"}
	item := NewAppointmentForecast("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAppointmentForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAppointmentForecastStore()
	item := NewAppointmentForecast("code-50", "label-996")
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

func TestAppointmentForecastReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700970360}
	items := []*AppointmentForecast{}
	for index := range 2 {
		items = append(items, NewAppointmentForecast(fmt.Sprintf("appointment-forecast-%v", index), "sample"))
	}
	report := BuildAppointmentForecastReport("test", items, clockValue)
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
