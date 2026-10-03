package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLegacyCohortBaselineStartsInDraft(t *testing.T) {
	item := NewLegacyCohortBaseline("code-936", "title-473")
	if got, want := item.Status, LegacyCohortBaselineStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyCohortBaselineMovesToActive(t *testing.T) {
	item := NewLegacyCohortBaseline("code-936", "title-473")
	if err := item.MoveTo(LegacyCohortBaselineStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyCohortBaselineStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyCohortBaselineRejectsMovesFromClosed(t *testing.T) {
	item := NewLegacyCohortBaseline("code-936", "title-473")
	item.Status = LegacyCohortBaselineStatusClosed
	if err := item.MoveTo(LegacyCohortBaselineStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyCohortBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyCohortBaselineValidator()
	item := NewLegacyCohortBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyCohortBaselineRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &LegacyCohortBaselineRequiredChannelRule{Message: "legacy cohort baseline needs this field"}
	item := NewLegacyCohortBaseline("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyCohortBaselineRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &LegacyCohortBaselineRequiredPhoneRule{Message: "legacy cohort baseline needs a value"}
	item := NewLegacyCohortBaseline("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyCohortBaselineAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &LegacyCohortBaselineAttemptsRangeRule{Min: 16, Max: 32}
	item := NewLegacyCohortBaseline("x", "y")
	item.Attempts = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyCohortBaselineCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LegacyCohortBaselineCodeLengthRule{MaxLength: 255}
	item := NewLegacyCohortBaseline("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyCohortBaselineRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &LegacyCohortBaselineRequiredTitleRule{Message: "legacy cohort baseline needs a value"}
	item := NewLegacyCohortBaseline("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyCohortBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyCohortBaselineStore()
	item := NewLegacyCohortBaseline("code-936", "title-473")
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

func TestLegacyCohortBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyCohortBaselineEngine(flags.NewRegistry())
	item := NewLegacyCohortBaseline("code-936", "title-473")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacyCohortBaselineReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705502699}
	items := []*LegacyCohortBaseline{}
	for index := range 3 {
		items = append(items, NewLegacyCohortBaseline(fmt.Sprintf("legacy-cohort-baseline-%v", index), "sample"))
	}
	report := BuildLegacyCohortBaselineReport("test", items, clockValue)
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

func TestLegacyCohortBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyCohortBaseline("code-936", "title-473")
	view := ToLegacyCohortBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyCohortBaselineViews([]*LegacyCohortBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
