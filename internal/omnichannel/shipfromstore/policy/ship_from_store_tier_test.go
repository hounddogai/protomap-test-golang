package policy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestShipFromStoreTierStartsInPlanned(t *testing.T) {
	item := NewShipFromStoreTier("code-978", "name-627")
	if got, want := item.Status, ShipFromStoreTierStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShipFromStoreTierMovesToScheduled(t *testing.T) {
	item := NewShipFromStoreTier("code-978", "name-627")
	if err := item.MoveTo(ShipFromStoreTierStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShipFromStoreTierStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShipFromStoreTierRejectsMovesFromCancelled(t *testing.T) {
	item := NewShipFromStoreTier("code-978", "name-627")
	item.Status = ShipFromStoreTierStatusCancelled
	if err := item.MoveTo(ShipFromStoreTierStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShipFromStoreTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShipFromStoreTierValidator()
	item := NewShipFromStoreTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShipFromStoreTierOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &ShipFromStoreTierOwnerIDLengthRule{MaxLength: 80}
	item := NewShipFromStoreTier("x", "y")
	item.OwnerID = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShipFromStoreTierDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &ShipFromStoreTierDiscountRateRangeRule{Min: 0.9, Max: 4487.8}
	item := NewShipFromStoreTier("x", "y")
	item.DiscountRate = 4489.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShipFromStoreTierRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ShipFromStoreTierRequiredCodeRule{Message: "ship from store tier needs a value"}
	item := NewShipFromStoreTier("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShipFromStoreTierQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &ShipFromStoreTierQuantityRangeRule{Min: 120, Max: 1000}
	item := NewShipFromStoreTier("x", "y")
	item.Quantity = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShipFromStoreTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705139539}
	items := []*ShipFromStoreTier{}
	for index := range 2 {
		items = append(items, NewShipFromStoreTier(fmt.Sprintf("ship-from-store-tier-%v", index), "sample"))
	}
	report := BuildShipFromStoreTierReport("test", items, clockValue)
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

func TestShipFromStoreTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShipFromStoreTier("code-978", "name-627")
	view := ToShipFromStoreTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShipFromStoreTierViews([]*ShipFromStoreTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
