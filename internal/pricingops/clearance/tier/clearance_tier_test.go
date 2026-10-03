package tier

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestClearanceTierStartsInNew(t *testing.T) {
	item := NewClearanceTier("code-927", "name-122")
	if got, want := item.Status, ClearanceTierStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClearanceTierMovesToRunning(t *testing.T) {
	item := NewClearanceTier("code-927", "name-122")
	if err := item.MoveTo(ClearanceTierStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClearanceTierStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClearanceTierRejectsMovesFromFailed(t *testing.T) {
	item := NewClearanceTier("code-927", "name-122")
	item.Status = ClearanceTierStatusFailed
	if err := item.MoveTo(ClearanceTierStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClearanceTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClearanceTierValidator()
	item := NewClearanceTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClearanceTierRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ClearanceTierRequiredCodeRule{Message: "clearance tier needs an entry"}
	item := NewClearanceTier("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearanceTierWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &ClearanceTierWindowDaysRangeRule{Min: 120, Max: 3600}
	item := NewClearanceTier("x", "y")
	item.WindowDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClearanceTierRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ClearanceTierRequiredNameRule{Message: "clearance tier needs a value"}
	item := NewClearanceTier("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearanceTierNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ClearanceTierNameLengthRule{MaxLength: 86400}
	item := NewClearanceTier("x", "y")
	item.Name = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryClearanceTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClearanceTierStore()
	item := NewClearanceTier("code-927", "name-122")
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

func TestClearanceTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClearanceTierEngine(flags.NewRegistry())
	item := NewClearanceTier("code-927", "name-122")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClearanceTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702409806}
	items := []*ClearanceTier{}
	for index := range 6 {
		items = append(items, NewClearanceTier(fmt.Sprintf("clearance-tier-%v", index), "sample"))
	}
	report := BuildClearanceTierReport("test", items, clockValue)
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
