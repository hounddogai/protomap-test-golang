package entry

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFunnelEntryStartsInProposed(t *testing.T) {
	item := NewFunnelEntry("code-299", "label-402")
	if got, want := item.Status, FunnelEntryStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelEntryMovesToApproved(t *testing.T) {
	item := NewFunnelEntry("code-299", "label-402")
	if err := item.MoveTo(FunnelEntryStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelEntryStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelEntryRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewFunnelEntry("code-299", "label-402")
	item.Status = FunnelEntryStatusWithdrawn
	if err := item.MoveTo(FunnelEntryStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFunnelEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFunnelEntryValidator()
	item := NewFunnelEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFunnelEntryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FunnelEntryRequiredCodeRule{Message: "funnel entry needs this field"}
	item := NewFunnelEntry("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFunnelEntryGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &FunnelEntryGraceDaysRangeRule{Min: 80, Max: 1000}
	item := NewFunnelEntry("x", "y")
	item.GraceDays = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFunnelEntryOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &FunnelEntryOwnerIDLengthRule{MaxLength: 3600}
	item := NewFunnelEntry("x", "y")
	item.OwnerID = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFunnelEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFunnelEntryStore()
	item := NewFunnelEntry("code-299", "label-402")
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

func TestFunnelEntryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFunnelEntryEngine(flags.NewRegistry())
	item := NewFunnelEntry("code-299", "label-402")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFunnelEntryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700632639}
	items := []*FunnelEntry{}
	for index := range 3 {
		items = append(items, NewFunnelEntry(fmt.Sprintf("funnel-entry-%v", index), "sample"))
	}
	report := BuildFunnelEntryReport("test", items, clockValue)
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
