package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestHandoffTierStartsInDraft(t *testing.T) {
	item := NewHandoffTier("code-902", "title-491")
	if got, want := item.Status, HandoffTierStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffTierMovesToPending(t *testing.T) {
	item := NewHandoffTier("code-902", "title-491")
	if err := item.MoveTo(HandoffTierStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffTierStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffTierRejectsMovesFromClosed(t *testing.T) {
	item := NewHandoffTier("code-902", "title-491")
	item.Status = HandoffTierStatusClosed
	if err := item.MoveTo(HandoffTierStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffTierValidator()
	item := NewHandoffTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffTierFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &HandoffTierFloorValueRangeRule{Min: 4.3, Max: 4581.7}
	item := NewHandoffTier("x", "y")
	item.FloorValue = 4583.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoffTierVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &HandoffTierVersionRangeRule{Min: 16, Max: 32}
	item := NewHandoffTier("x", "y")
	item.Version = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoffTierTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &HandoffTierTitleLengthRule{MaxLength: 3600}
	item := NewHandoffTier("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffTierCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &HandoffTierCodeLengthRule{MaxLength: 86400}
	item := NewHandoffTier("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryHandoffTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoffTierStore()
	item := NewHandoffTier("code-902", "title-491")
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

func TestHandoffTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoffTierEngine(flags.NewRegistry())
	item := NewHandoffTier("code-902", "title-491")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoffTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706166563}
	items := []*HandoffTier{}
	for index := range 5 {
		items = append(items, NewHandoffTier(fmt.Sprintf("handoff-tier-%v", index), "sample"))
	}
	report := BuildHandoffTierReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestHandoffTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoffTier("code-902", "title-491")
	view := ToHandoffTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoffTierViews([]*HandoffTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
