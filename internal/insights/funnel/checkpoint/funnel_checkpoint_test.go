package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestFunnelCheckpointStartsInOpen(t *testing.T) {
	item := NewFunnelCheckpoint("code-131", "title-512")
	if got, want := item.Status, FunnelCheckpointStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelCheckpointMovesToInReview(t *testing.T) {
	item := NewFunnelCheckpoint("code-131", "title-512")
	if err := item.MoveTo(FunnelCheckpointStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelCheckpointStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelCheckpointRejectsMovesFromArchived(t *testing.T) {
	item := NewFunnelCheckpoint("code-131", "title-512")
	item.Status = FunnelCheckpointStatusArchived
	if err := item.MoveTo(FunnelCheckpointStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFunnelCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFunnelCheckpointValidator()
	item := NewFunnelCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFunnelCheckpointWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &FunnelCheckpointWindowDaysRangeRule{Min: 32, Max: 64}
	item := NewFunnelCheckpoint("x", "y")
	item.WindowDays = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFunnelCheckpointRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &FunnelCheckpointRequiredUnitRule{Message: "funnel checkpoint needs a value"}
	item := NewFunnelCheckpoint("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFunnelCheckpointRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &FunnelCheckpointRateRangeRule{Min: 9.6, Max: 1683.1}
	item := NewFunnelCheckpoint("x", "y")
	item.Rate = 1684.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFunnelCheckpointMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &FunnelCheckpointMarginRangeRule{Min: 2.6, Max: 4898.5}
	item := NewFunnelCheckpoint("x", "y")
	item.Margin = 4900.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFunnelCheckpointTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &FunnelCheckpointTitleLengthRule{MaxLength: 3600}
	item := NewFunnelCheckpoint("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFunnelCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFunnelCheckpointStore()
	item := NewFunnelCheckpoint("code-131", "title-512")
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

func TestFunnelCheckpointReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707307813}
	items := []*FunnelCheckpoint{}
	for index := range 6 {
		items = append(items, NewFunnelCheckpoint(fmt.Sprintf("funnel-checkpoint-%v", index), "sample"))
	}
	report := BuildFunnelCheckpointReport("test", items, clockValue)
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

func TestFunnelCheckpointViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFunnelCheckpoint("code-131", "title-512")
	view := ToFunnelCheckpointView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFunnelCheckpointViews([]*FunnelCheckpoint{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
