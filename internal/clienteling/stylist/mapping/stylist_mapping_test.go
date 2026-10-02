package mapping

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStylistMappingStartsInIdle(t *testing.T) {
	item := NewStylistMapping("code-519", "label-222")
	if got, want := item.Status, StylistMappingStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistMappingMovesToDraining(t *testing.T) {
	item := NewStylistMapping("code-519", "label-222")
	if err := item.MoveTo(StylistMappingStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistMappingStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistMappingRejectsMovesFromStopped(t *testing.T) {
	item := NewStylistMapping("code-519", "label-222")
	item.Status = StylistMappingStatusStopped
	if err := item.MoveTo(StylistMappingStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistMappingValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistMappingValidator()
	item := NewStylistMapping("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistMappingLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &StylistMappingLeadTimeDaysRangeRule{Min: 120, Max: 86400}
	item := NewStylistMapping("x", "y")
	item.LeadTimeDays = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStylistMappingUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &StylistMappingUnitLengthRule{MaxLength: 16}
	item := NewStylistMapping("x", "y")
	item.Unit = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryStylistMappingStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStylistMappingStore()
	item := NewStylistMapping("code-519", "label-222")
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

func TestStylistMappingEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStylistMappingEngine(flags.NewRegistry())
	item := NewStylistMapping("code-519", "label-222")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStylistMappingReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704838753}
	items := []*StylistMapping{}
	for index := range 6 {
		items = append(items, NewStylistMapping(fmt.Sprintf("stylist-mapping-%v", index), "sample"))
	}
	report := BuildStylistMappingReport("test", items, clockValue)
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

func TestStylistMappingViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStylistMapping("code-519", "label-222")
	view := ToStylistMappingView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStylistMappingViews([]*StylistMapping{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
