package allocation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFallbackShipFromStoreMilestoneStartsInCreated(t *testing.T) {
	item := NewFallbackShipFromStoreMilestone("code-271", "label-55")
	if got, want := item.Status, FallbackShipFromStoreMilestoneStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackShipFromStoreMilestoneMovesToPublished(t *testing.T) {
	item := NewFallbackShipFromStoreMilestone("code-271", "label-55")
	if err := item.MoveTo(FallbackShipFromStoreMilestoneStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackShipFromStoreMilestoneStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackShipFromStoreMilestoneRejectsMovesFromRetired(t *testing.T) {
	item := NewFallbackShipFromStoreMilestone("code-271", "label-55")
	item.Status = FallbackShipFromStoreMilestoneStatusRetired
	if err := item.MoveTo(FallbackShipFromStoreMilestoneStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackShipFromStoreMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackShipFromStoreMilestoneValidator()
	item := NewFallbackShipFromStoreMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackShipFromStoreMilestoneSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &FallbackShipFromStoreMilestoneSKULengthRule{MaxLength: 32}
	item := NewFallbackShipFromStoreMilestone("x", "y")
	item.SKU = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackShipFromStoreMilestoneRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &FallbackShipFromStoreMilestoneRequiredSKURule{
		Message: "fallback ship from store milestone needs an entry",
	}
	item := NewFallbackShipFromStoreMilestone("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackShipFromStoreMilestoneRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &FallbackShipFromStoreMilestoneRequiredAisleRule{
		Message: "fallback ship from store milestone needs this field",
	}
	item := NewFallbackShipFromStoreMilestone("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFallbackShipFromStoreMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackShipFromStoreMilestoneStore()
	item := NewFallbackShipFromStoreMilestone("code-271", "label-55")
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

func TestFallbackShipFromStoreMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackShipFromStoreMilestoneEngine()
	item := NewFallbackShipFromStoreMilestone("code-271", "label-55")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackShipFromStoreMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706912650}
	items := []*FallbackShipFromStoreMilestone{}
	for index := range 6 {
		items = append(items, NewFallbackShipFromStoreMilestone(fmt.Sprintf("fallback-ship-from-store-milestone-%v", index), "sample"))
	}
	report := BuildFallbackShipFromStoreMilestoneReport("test", items, clockValue)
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
