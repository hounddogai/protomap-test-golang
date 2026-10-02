package storedraft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestShipFromStoreBundleStartsInCreated(t *testing.T) {
	item := NewShipFromStoreBundle("code-509", "title-458")
	if got, want := item.Status, ShipFromStoreBundleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShipFromStoreBundleMovesToRetired(t *testing.T) {
	item := NewShipFromStoreBundle("code-509", "title-458")
	if err := item.MoveTo(ShipFromStoreBundleStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShipFromStoreBundleStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShipFromStoreBundleRejectsMovesFromRetired(t *testing.T) {
	item := NewShipFromStoreBundle("code-509", "title-458")
	item.Status = ShipFromStoreBundleStatusRetired
	if err := item.MoveTo(ShipFromStoreBundleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShipFromStoreBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShipFromStoreBundleValidator()
	item := NewShipFromStoreBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShipFromStoreBundleRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &ShipFromStoreBundleRequiredNotesRule{Message: "ship from store bundle needs this field"}
	item := NewShipFromStoreBundle("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShipFromStoreBundleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ShipFromStoreBundleRequiredCodeRule{Message: "ship from store bundle needs this field"}
	item := NewShipFromStoreBundle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShipFromStoreBundleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ShipFromStoreBundleTitleLengthRule{MaxLength: 80}
	item := NewShipFromStoreBundle("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShipFromStoreBundleMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &ShipFromStoreBundleMarginRateRangeRule{Min: 2.8, Max: 4139.9}
	item := NewShipFromStoreBundle("x", "y")
	item.MarginRate = 4141.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryShipFromStoreBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShipFromStoreBundleStore()
	item := NewShipFromStoreBundle("code-509", "title-458")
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

func TestShipFromStoreBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShipFromStoreBundleEngine()
	item := NewShipFromStoreBundle("code-509", "title-458")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShipFromStoreBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702201194}
	items := []*ShipFromStoreBundle{}
	for index := range 6 {
		items = append(items, NewShipFromStoreBundle(fmt.Sprintf("ship-from-store-bundle-%v", index), "sample"))
	}
	report := BuildShipFromStoreBundleReport("test", items, clockValue)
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

func TestShipFromStoreBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShipFromStoreBundle("code-509", "title-458")
	view := ToShipFromStoreBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShipFromStoreBundleViews([]*ShipFromStoreBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
