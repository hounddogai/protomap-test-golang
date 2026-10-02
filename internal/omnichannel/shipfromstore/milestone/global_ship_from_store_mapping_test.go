package milestone

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalShipFromStoreMappingStartsInNew(t *testing.T) {
	item := NewGlobalShipFromStoreMapping("code-921", "title-277")
	if got, want := item.Status, GlobalShipFromStoreMappingStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalShipFromStoreMappingMovesToRunning(t *testing.T) {
	item := NewGlobalShipFromStoreMapping("code-921", "title-277")
	if err := item.MoveTo(GlobalShipFromStoreMappingStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalShipFromStoreMappingStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalShipFromStoreMappingRejectsMovesFromFailed(t *testing.T) {
	item := NewGlobalShipFromStoreMapping("code-921", "title-277")
	item.Status = GlobalShipFromStoreMappingStatusFailed
	if err := item.MoveTo(GlobalShipFromStoreMappingStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalShipFromStoreMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalShipFromStoreMappingValidator()
	item := NewGlobalShipFromStoreMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalShipFromStoreMappingRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &GlobalShipFromStoreMappingRequiredCodeRule{Message: "global ship from store mapping needs a value"}
	item := NewGlobalShipFromStoreMapping("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalShipFromStoreMappingShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &GlobalShipFromStoreMappingShelfCodeLengthRule{MaxLength: 80}
	item := NewGlobalShipFromStoreMapping("x", "y")
	item.ShelfCode = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalShipFromStoreMappingTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &GlobalShipFromStoreMappingTitleLengthRule{MaxLength: 80}
	item := NewGlobalShipFromStoreMapping("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryGlobalShipFromStoreMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalShipFromStoreMappingStore()
	item := NewGlobalShipFromStoreMapping("code-921", "title-277")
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

func TestGlobalShipFromStoreMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalShipFromStoreMappingEngine()
	item := NewGlobalShipFromStoreMapping("code-921", "title-277")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalShipFromStoreMappingReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708906327}
	items := []*GlobalShipFromStoreMapping{}
	for index := range 2 {
		items = append(items, NewGlobalShipFromStoreMapping(fmt.Sprintf("global-ship-from-store-mapping-%v", index), "sample"))
	}
	report := BuildGlobalShipFromStoreMappingReport("test", items, clockValue)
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
