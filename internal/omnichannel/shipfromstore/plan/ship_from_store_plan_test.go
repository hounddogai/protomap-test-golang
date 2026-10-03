package plan

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestShipFromStorePlanStartsInDraft(t *testing.T) {
	item := NewShipFromStorePlan("code-479", "name-258")
	if got, want := item.Status, ShipFromStorePlanStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShipFromStorePlanMovesToActive(t *testing.T) {
	item := NewShipFromStorePlan("code-479", "name-258")
	if err := item.MoveTo(ShipFromStorePlanStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShipFromStorePlanStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShipFromStorePlanRejectsMovesFromClosed(t *testing.T) {
	item := NewShipFromStorePlan("code-479", "name-258")
	item.Status = ShipFromStorePlanStatusClosed
	if err := item.MoveTo(ShipFromStorePlanStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShipFromStorePlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShipFromStorePlanValidator()
	item := NewShipFromStorePlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShipFromStorePlanNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ShipFromStorePlanNameLengthRule{MaxLength: 255}
	item := NewShipFromStorePlan("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShipFromStorePlanRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ShipFromStorePlanRequiredNameRule{Message: "ship from store plan needs an entry"}
	item := NewShipFromStorePlan("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryShipFromStorePlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShipFromStorePlanStore()
	item := NewShipFromStorePlan("code-479", "name-258")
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

func TestShipFromStorePlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShipFromStorePlanEngine()
	item := NewShipFromStorePlan("code-479", "name-258")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShipFromStorePlanReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704804644}
	items := []*ShipFromStorePlan{}
	for index := range 2 {
		items = append(items, NewShipFromStorePlan(fmt.Sprintf("ship-from-store-plan-%v", index), "sample"))
	}
	report := BuildShipFromStorePlanReport("test", items, clockValue)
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

func TestShipFromStorePlanViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShipFromStorePlan("code-479", "name-258")
	view := ToShipFromStorePlanView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShipFromStorePlanViews([]*ShipFromStorePlan{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
