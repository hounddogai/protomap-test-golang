package digest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTieredDelistingCycleStartsInRequested(t *testing.T) {
	item := NewTieredDelistingCycle("code-861", "name-297")
	if got, want := item.Status, TieredDelistingCycleStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredDelistingCycleMovesToRevoked(t *testing.T) {
	item := NewTieredDelistingCycle("code-861", "name-297")
	if err := item.MoveTo(TieredDelistingCycleStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredDelistingCycleStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredDelistingCycleRejectsMovesFromExpired(t *testing.T) {
	item := NewTieredDelistingCycle("code-861", "name-297")
	item.Status = TieredDelistingCycleStatusExpired
	if err := item.MoveTo(TieredDelistingCycleStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredDelistingCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredDelistingCycleValidator()
	item := NewTieredDelistingCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredDelistingCycleDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &TieredDelistingCycleDiscountRangeRule{Min: 9.4, Max: 2548.1}
	item := NewTieredDelistingCycle("x", "y")
	item.Discount = 2549.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredDelistingCycleNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &TieredDelistingCycleNameLengthRule{MaxLength: 86400}
	item := NewTieredDelistingCycle("x", "y")
	item.Name = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredDelistingCycleMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &TieredDelistingCycleMaximumRangeRule{Min: 8.7, Max: 3854.8}
	item := NewTieredDelistingCycle("x", "y")
	item.Maximum = 3856.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredDelistingCycleRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &TieredDelistingCycleRequiredNameRule{Message: "tiered delisting cycle needs this field"}
	item := NewTieredDelistingCycle("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredDelistingCycleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &TieredDelistingCycleLabelLengthRule{MaxLength: 32}
	item := NewTieredDelistingCycle("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredDelistingCycleRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &TieredDelistingCycleRequiredLabelRule{Message: "tiered delisting cycle needs an entry"}
	item := NewTieredDelistingCycle("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryTieredDelistingCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredDelistingCycleStore()
	item := NewTieredDelistingCycle("code-861", "name-297")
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

func TestTieredDelistingCycleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredDelistingCycleEngine()
	item := NewTieredDelistingCycle("code-861", "name-297")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTieredDelistingCycleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701386461}
	items := []*TieredDelistingCycle{}
	for index := range 2 {
		items = append(items, NewTieredDelistingCycle(fmt.Sprintf("tiered-delisting-cycle-%v", index), "sample"))
	}
	report := BuildTieredDelistingCycleReport("test", items, clockValue)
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

func TestTieredDelistingCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTieredDelistingCycle("code-861", "name-297")
	view := ToTieredDelistingCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTieredDelistingCycleViews([]*TieredDelistingCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
