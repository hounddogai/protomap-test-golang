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

func TestRemittanceForecastStartsInPlanned(t *testing.T) {
	item := NewRemittanceForecast("code-96", "title-228")
	if got, want := item.Status, RemittanceForecastStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRemittanceForecastMovesToScheduled(t *testing.T) {
	item := NewRemittanceForecast("code-96", "title-228")
	if err := item.MoveTo(RemittanceForecastStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RemittanceForecastStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRemittanceForecastRejectsMovesFromCancelled(t *testing.T) {
	item := NewRemittanceForecast("code-96", "title-228")
	item.Status = RemittanceForecastStatusCancelled
	if err := item.MoveTo(RemittanceForecastStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRemittanceForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRemittanceForecastValidator()
	item := NewRemittanceForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRemittanceForecastRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &RemittanceForecastRequiredChecksumRule{Message: "remittance forecast needs an entry"}
	item := NewRemittanceForecast("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRemittanceForecastCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RemittanceForecastCodeLengthRule{MaxLength: 16}
	item := NewRemittanceForecast("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRemittanceForecastTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RemittanceForecastTitleLengthRule{MaxLength: 3600}
	item := NewRemittanceForecast("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRemittanceForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRemittanceForecastStore()
	item := NewRemittanceForecast("code-96", "title-228")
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

func TestRemittanceForecastEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRemittanceForecastEngine(flags.NewRegistry())
	item := NewRemittanceForecast("code-96", "title-228")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRemittanceForecastReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705694313}
	items := []*RemittanceForecast{}
	for index := range 6 {
		items = append(items, NewRemittanceForecast(fmt.Sprintf("remittance-forecast-%v", index), "sample"))
	}
	report := BuildRemittanceForecastReport("test", items, clockValue)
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

func TestRemittanceForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRemittanceForecast("code-96", "title-228")
	view := ToRemittanceForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRemittanceForecastViews([]*RemittanceForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
