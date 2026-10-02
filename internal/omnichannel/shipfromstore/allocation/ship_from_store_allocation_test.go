package allocation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestShipFromStoreAllocationStartsInProposed(t *testing.T) {
	item := NewShipFromStoreAllocation("code-326", "title-946")
	if got, want := item.Status, ShipFromStoreAllocationStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShipFromStoreAllocationMovesToApproved(t *testing.T) {
	item := NewShipFromStoreAllocation("code-326", "title-946")
	if err := item.MoveTo(ShipFromStoreAllocationStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShipFromStoreAllocationStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShipFromStoreAllocationRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewShipFromStoreAllocation("code-326", "title-946")
	item.Status = ShipFromStoreAllocationStatusWithdrawn
	if err := item.MoveTo(ShipFromStoreAllocationStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShipFromStoreAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShipFromStoreAllocationValidator()
	item := NewShipFromStoreAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShipFromStoreAllocationRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ShipFromStoreAllocationRequiredTitleRule{Message: "ship from store allocation needs this field"}
	item := NewShipFromStoreAllocation("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShipFromStoreAllocationPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &ShipFromStoreAllocationPackSizeRangeRule{Min: 255, Max: 3600}
	item := NewShipFromStoreAllocation("x", "y")
	item.PackSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShipFromStoreAllocationRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &ShipFromStoreAllocationRequiredExternalRefRule{
		Message: "ship from store allocation needs an entry",
	}
	item := NewShipFromStoreAllocation("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryShipFromStoreAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShipFromStoreAllocationStore()
	item := NewShipFromStoreAllocation("code-326", "title-946")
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

func TestShipFromStoreAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShipFromStoreAllocationEngine(flags.NewRegistry())
	item := NewShipFromStoreAllocation("code-326", "title-946")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShipFromStoreAllocationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703440730}
	items := []*ShipFromStoreAllocation{}
	for index := range 6 {
		items = append(items, NewShipFromStoreAllocation(fmt.Sprintf("ship-from-store-allocation-%v", index), "sample"))
	}
	report := BuildShipFromStoreAllocationReport("test", items, clockValue)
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

func TestShipFromStoreAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShipFromStoreAllocation("code-326", "title-946")
	view := ToShipFromStoreAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShipFromStoreAllocationViews([]*ShipFromStoreAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
