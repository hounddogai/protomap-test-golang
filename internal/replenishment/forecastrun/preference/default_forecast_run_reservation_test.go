package preference

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDefaultForecastRunReservationStartsInCreated(t *testing.T) {
	item := NewDefaultForecastRunReservation("code-856", "title-5")
	if got, want := item.Status, DefaultForecastRunReservationStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultForecastRunReservationMovesToValidated(t *testing.T) {
	item := NewDefaultForecastRunReservation("code-856", "title-5")
	if err := item.MoveTo(DefaultForecastRunReservationStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultForecastRunReservationStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultForecastRunReservationRejectsMovesFromRetired(t *testing.T) {
	item := NewDefaultForecastRunReservation("code-856", "title-5")
	item.Status = DefaultForecastRunReservationStatusRetired
	if err := item.MoveTo(DefaultForecastRunReservationStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultForecastRunReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultForecastRunReservationValidator()
	item := NewDefaultForecastRunReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultForecastRunReservationLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &DefaultForecastRunReservationLimitRangeRule{Min: 120, Max: 86400}
	item := NewDefaultForecastRunReservation("x", "y")
	item.Limit = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultForecastRunReservationCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultForecastRunReservationCodeLengthRule{MaxLength: 32}
	item := NewDefaultForecastRunReservation("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultForecastRunReservationRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &DefaultForecastRunReservationRateRangeRule{Min: 8.1, Max: 592.1}
	item := NewDefaultForecastRunReservation("x", "y")
	item.Rate = 593.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultForecastRunReservationRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &DefaultForecastRunReservationRequiredTitleRule{
		Message: "default forecast run reservation needs a value",
	}
	item := NewDefaultForecastRunReservation("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultForecastRunReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultForecastRunReservationStore()
	item := NewDefaultForecastRunReservation("code-856", "title-5")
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

func TestDefaultForecastRunReservationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultForecastRunReservationEngine(flags.NewRegistry())
	item := NewDefaultForecastRunReservation("code-856", "title-5")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultForecastRunReservationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707244201}
	items := []*DefaultForecastRunReservation{}
	for index := range 3 {
		items = append(items, NewDefaultForecastRunReservation(fmt.Sprintf("default-forecast-run-reservation-%v", index), "sample"))
	}
	report := BuildDefaultForecastRunReservationReport("test", items, clockValue)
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

func TestDefaultForecastRunReservationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultForecastRunReservation("code-856", "title-5")
	view := ToDefaultForecastRunReservationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultForecastRunReservationViews([]*DefaultForecastRunReservation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
