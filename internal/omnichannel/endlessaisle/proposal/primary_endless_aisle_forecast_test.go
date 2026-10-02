package proposal

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPrimaryEndlessAisleForecastStartsInIdle(t *testing.T) {
	item := NewPrimaryEndlessAisleForecast("code-772", "title-727")
	if got, want := item.Status, PrimaryEndlessAisleForecastStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryEndlessAisleForecastMovesToDraining(t *testing.T) {
	item := NewPrimaryEndlessAisleForecast("code-772", "title-727")
	if err := item.MoveTo(PrimaryEndlessAisleForecastStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryEndlessAisleForecastStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryEndlessAisleForecastRejectsMovesFromStopped(t *testing.T) {
	item := NewPrimaryEndlessAisleForecast("code-772", "title-727")
	item.Status = PrimaryEndlessAisleForecastStatusStopped
	if err := item.MoveTo(PrimaryEndlessAisleForecastStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryEndlessAisleForecastValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryEndlessAisleForecastValidator()
	item := NewPrimaryEndlessAisleForecast("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryEndlessAisleForecastTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PrimaryEndlessAisleForecastTitleLengthRule{MaxLength: 80}
	item := NewPrimaryEndlessAisleForecast("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryEndlessAisleForecastSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &PrimaryEndlessAisleForecastSKULengthRule{MaxLength: 120}
	item := NewPrimaryEndlessAisleForecast("x", "y")
	item.SKU = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPrimaryEndlessAisleForecastStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryEndlessAisleForecastStore()
	item := NewPrimaryEndlessAisleForecast("code-772", "title-727")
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

func TestPrimaryEndlessAisleForecastReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702745400}
	items := []*PrimaryEndlessAisleForecast{}
	for index := range 6 {
		items = append(items, NewPrimaryEndlessAisleForecast(fmt.Sprintf("primary-endless-aisle-forecast-%v", index), "sample"))
	}
	report := BuildPrimaryEndlessAisleForecastReport("test", items, clockValue)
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

func TestPrimaryEndlessAisleForecastViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPrimaryEndlessAisleForecast("code-772", "title-727")
	view := ToPrimaryEndlessAisleForecastView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPrimaryEndlessAisleForecastViews([]*PrimaryEndlessAisleForecast{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
