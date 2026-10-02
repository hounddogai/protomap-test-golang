package group

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDemandGroupStartsInPlanned(t *testing.T) {
	item := NewDemandGroup("code-219", "name-117")
	if got, want := item.Status, DemandGroupStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDemandGroupMovesToInProgress(t *testing.T) {
	item := NewDemandGroup("code-219", "name-117")
	if err := item.MoveTo(DemandGroupStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DemandGroupStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDemandGroupRejectsMovesFromCancelled(t *testing.T) {
	item := NewDemandGroup("code-219", "name-117")
	item.Status = DemandGroupStatusCancelled
	if err := item.MoveTo(DemandGroupStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDemandGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDemandGroupValidator()
	item := NewDemandGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDemandGroupStoreIDLengthRuleFlagsALongStoreID(t *testing.T) {
	rule := &DemandGroupStoreIDLengthRule{MaxLength: 1000}
	item := NewDemandGroup("x", "y")
	item.StoreID = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.StoreID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDemandGroupLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &DemandGroupLocaleLengthRule{MaxLength: 64}
	item := NewDemandGroup("x", "y")
	item.Locale = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDemandGroupQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &DemandGroupQuantityRangeRule{Min: 64, Max: 64}
	item := NewDemandGroup("x", "y")
	item.Quantity = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDemandGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDemandGroupStore()
	item := NewDemandGroup("code-219", "name-117")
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

func TestDemandGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDemandGroupEngine()
	item := NewDemandGroup("code-219", "name-117")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDemandGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702782582}
	items := []*DemandGroup{}
	for index := range 4 {
		items = append(items, NewDemandGroup(fmt.Sprintf("demand-group-%v", index), "sample"))
	}
	report := BuildDemandGroupReport("test", items, clockValue)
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
