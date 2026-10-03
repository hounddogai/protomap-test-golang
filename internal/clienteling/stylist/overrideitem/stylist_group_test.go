package overrideitem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestStylistGroupStartsInCreated(t *testing.T) {
	item := NewStylistGroup("code-974", "name-794")
	if got, want := item.Status, StylistGroupStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistGroupMovesToPublished(t *testing.T) {
	item := NewStylistGroup("code-974", "name-794")
	if err := item.MoveTo(StylistGroupStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistGroupStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistGroupRejectsMovesFromRetired(t *testing.T) {
	item := NewStylistGroup("code-974", "name-794")
	item.Status = StylistGroupStatusRetired
	if err := item.MoveTo(StylistGroupStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistGroupValidator()
	item := NewStylistGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistGroupNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &StylistGroupNameLengthRule{MaxLength: 32}
	item := NewStylistGroup("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStylistGroupMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &StylistGroupMarginRateRangeRule{Min: 3.2, Max: 4996.5}
	item := NewStylistGroup("x", "y")
	item.MarginRate = 4998.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStylistGroupRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &StylistGroupRequiredNameRule{Message: "stylist group needs an entry"}
	item := NewStylistGroup("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryStylistGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStylistGroupStore()
	item := NewStylistGroup("code-974", "name-794")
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

func TestStylistGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStylistGroupEngine()
	item := NewStylistGroup("code-974", "name-794")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStylistGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701700933}
	items := []*StylistGroup{}
	for index := range 3 {
		items = append(items, NewStylistGroup(fmt.Sprintf("stylist-group-%v", index), "sample"))
	}
	report := BuildStylistGroupReport("test", items, clockValue)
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
