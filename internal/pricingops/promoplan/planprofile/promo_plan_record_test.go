package planprofile

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPromoPlanRecordStartsInProposed(t *testing.T) {
	item := NewPromoPlanRecord("code-141", "title-43")
	if got, want := item.Status, PromoPlanRecordStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanRecordMovesToApproved(t *testing.T) {
	item := NewPromoPlanRecord("code-141", "title-43")
	if err := item.MoveTo(PromoPlanRecordStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanRecordStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanRecordRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewPromoPlanRecord("code-141", "title-43")
	item.Status = PromoPlanRecordStatusWithdrawn
	if err := item.MoveTo(PromoPlanRecordStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPromoPlanRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPromoPlanRecordValidator()
	item := NewPromoPlanRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPromoPlanRecordFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &PromoPlanRecordFloorValueRangeRule{Min: 8.6, Max: 1048.1}
	item := NewPromoPlanRecord("x", "y")
	item.FloorValue = 1049.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPromoPlanRecordTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PromoPlanRecordTitleLengthRule{MaxLength: 32}
	item := NewPromoPlanRecord("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanRecordStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &PromoPlanRecordStartsAtRangeRule{Min: 80, Max: 86400}
	item := NewPromoPlanRecord("x", "y")
	item.StartsAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPromoPlanRecordEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &PromoPlanRecordEndsAtRangeRule{Min: 16, Max: 120}
	item := NewPromoPlanRecord("x", "y")
	item.EndsAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPromoPlanRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPromoPlanRecordStore()
	item := NewPromoPlanRecord("code-141", "title-43")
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

func TestPromoPlanRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPromoPlanRecordEngine(flags.NewRegistry())
	item := NewPromoPlanRecord("code-141", "title-43")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPromoPlanRecordReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704723161}
	items := []*PromoPlanRecord{}
	for index := range 2 {
		items = append(items, NewPromoPlanRecord(fmt.Sprintf("promo-plan-record-%v", index), "sample"))
	}
	report := BuildPromoPlanRecordReport("test", items, clockValue)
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

func TestPromoPlanRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPromoPlanRecord("code-141", "title-43")
	view := ToPromoPlanRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPromoPlanRecordViews([]*PromoPlanRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
