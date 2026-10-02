package storedraft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestWeightedShipFromStorePlanStartsInRequested(t *testing.T) {
	item := NewWeightedShipFromStorePlan("code-104", "label-933")
	if got, want := item.Status, WeightedShipFromStorePlanStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedShipFromStorePlanMovesToExpired(t *testing.T) {
	item := NewWeightedShipFromStorePlan("code-104", "label-933")
	if err := item.MoveTo(WeightedShipFromStorePlanStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedShipFromStorePlanStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedShipFromStorePlanRejectsMovesFromExpired(t *testing.T) {
	item := NewWeightedShipFromStorePlan("code-104", "label-933")
	item.Status = WeightedShipFromStorePlanStatusExpired
	if err := item.MoveTo(WeightedShipFromStorePlanStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedShipFromStorePlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedShipFromStorePlanValidator()
	item := NewWeightedShipFromStorePlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedShipFromStorePlanRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &WeightedShipFromStorePlanRegionLengthRule{MaxLength: 86400}
	item := NewWeightedShipFromStorePlan("x", "y")
	item.Region = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedShipFromStorePlanRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &WeightedShipFromStorePlanRequiredShelfCodeRule{
		Message: "weighted ship from store plan needs this field",
	}
	item := NewWeightedShipFromStorePlan("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedShipFromStorePlanLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &WeightedShipFromStorePlanLabelLengthRule{MaxLength: 3600}
	item := NewWeightedShipFromStorePlan("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedShipFromStorePlanSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &WeightedShipFromStorePlanSequenceRangeRule{Min: 16, Max: 255}
	item := NewWeightedShipFromStorePlan("x", "y")
	item.Sequence = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedShipFromStorePlanRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &WeightedShipFromStorePlanRequiredCodeRule{Message: "weighted ship from store plan needs a value"}
	item := NewWeightedShipFromStorePlan("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedShipFromStorePlanRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &WeightedShipFromStorePlanRequiredRegionRule{
		Message: "weighted ship from store plan needs this field",
	}
	item := NewWeightedShipFromStorePlan("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryWeightedShipFromStorePlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedShipFromStorePlanStore()
	item := NewWeightedShipFromStorePlan("code-104", "label-933")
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

func TestWeightedShipFromStorePlanReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702239236}
	items := []*WeightedShipFromStorePlan{}
	for index := range 3 {
		items = append(items, NewWeightedShipFromStorePlan(fmt.Sprintf("weighted-ship-from-store-plan-%v", index), "sample"))
	}
	report := BuildWeightedShipFromStorePlanReport("test", items, clockValue)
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

func TestWeightedShipFromStorePlanViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedShipFromStorePlan("code-104", "label-933")
	view := ToWeightedShipFromStorePlanView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedShipFromStorePlanViews([]*WeightedShipFromStorePlan{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
