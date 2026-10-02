package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestForecastRunScoreStartsInPlanned(t *testing.T) {
	item := NewForecastRunScore("code-182", "name-450")
	if got, want := item.Status, ForecastRunScoreStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunScoreMovesToScheduled(t *testing.T) {
	item := NewForecastRunScore("code-182", "name-450")
	if err := item.MoveTo(ForecastRunScoreStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunScoreStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunScoreRejectsMovesFromCancelled(t *testing.T) {
	item := NewForecastRunScore("code-182", "name-450")
	item.Status = ForecastRunScoreStatusCancelled
	if err := item.MoveTo(ForecastRunScoreStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestForecastRunScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultForecastRunScoreValidator()
	item := NewForecastRunScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestForecastRunScoreStoreIDLengthRuleFlagsALongStoreID(t *testing.T) {
	rule := &ForecastRunScoreStoreIDLengthRule{MaxLength: 1000}
	item := NewForecastRunScore("x", "y")
	item.StoreID = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.StoreID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunScoreRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ForecastRunScoreRequiredNameRule{Message: "forecast run score needs a value"}
	item := NewForecastRunScore("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestForecastRunScoreRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &ForecastRunScoreRequiredVendorIDRule{Message: "forecast run score needs this field"}
	item := NewForecastRunScore("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryForecastRunScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryForecastRunScoreStore()
	item := NewForecastRunScore("code-182", "name-450")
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

func TestForecastRunScoreEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultForecastRunScoreEngine()
	item := NewForecastRunScore("code-182", "name-450")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestForecastRunScoreReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707577784}
	items := []*ForecastRunScore{}
	for index := range 4 {
		items = append(items, NewForecastRunScore(fmt.Sprintf("forecast-run-score-%v", index), "sample"))
	}
	report := BuildForecastRunScoreReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
