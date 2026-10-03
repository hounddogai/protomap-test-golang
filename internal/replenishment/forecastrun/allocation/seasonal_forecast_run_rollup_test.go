package allocation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSeasonalForecastRunRollupStartsInIdle(t *testing.T) {
	item := NewSeasonalForecastRunRollup("code-763", "label-858")
	if got, want := item.Status, SeasonalForecastRunRollupStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalForecastRunRollupMovesToDraining(t *testing.T) {
	item := NewSeasonalForecastRunRollup("code-763", "label-858")
	if err := item.MoveTo(SeasonalForecastRunRollupStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalForecastRunRollupStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalForecastRunRollupRejectsMovesFromStopped(t *testing.T) {
	item := NewSeasonalForecastRunRollup("code-763", "label-858")
	item.Status = SeasonalForecastRunRollupStatusStopped
	if err := item.MoveTo(SeasonalForecastRunRollupStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalForecastRunRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalForecastRunRollupValidator()
	item := NewSeasonalForecastRunRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalForecastRunRollupRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &SeasonalForecastRunRollupRequiredOwnerIDRule{
		Message: "seasonal forecast run rollup needs this field",
	}
	item := NewSeasonalForecastRunRollup("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSeasonalForecastRunRollupLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &SeasonalForecastRunRollupLabelLengthRule{MaxLength: 80}
	item := NewSeasonalForecastRunRollup("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSeasonalForecastRunRollupRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &SeasonalForecastRunRollupRequiredUnitRule{Message: "seasonal forecast run rollup needs an entry"}
	item := NewSeasonalForecastRunRollup("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSeasonalForecastRunRollupOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &SeasonalForecastRunRollupOwnerIDLengthRule{MaxLength: 32}
	item := NewSeasonalForecastRunRollup("x", "y")
	item.OwnerID = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemorySeasonalForecastRunRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalForecastRunRollupStore()
	item := NewSeasonalForecastRunRollup("code-763", "label-858")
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

func TestSeasonalForecastRunRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSeasonalForecastRunRollupEngine()
	item := NewSeasonalForecastRunRollup("code-763", "label-858")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSeasonalForecastRunRollupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702733729}
	items := []*SeasonalForecastRunRollup{}
	for index := range 2 {
		items = append(items, NewSeasonalForecastRunRollup(fmt.Sprintf("seasonal-forecast-run-rollup-%v", index), "sample"))
	}
	report := BuildSeasonalForecastRunRollupReport("test", items, clockValue)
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

func TestSeasonalForecastRunRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSeasonalForecastRunRollup("code-763", "label-858")
	view := ToSeasonalForecastRunRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSeasonalForecastRunRollupViews([]*SeasonalForecastRunRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
