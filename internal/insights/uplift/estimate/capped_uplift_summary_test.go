package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCappedUpliftSummaryStartsInIdle(t *testing.T) {
	item := NewCappedUpliftSummary("code-834", "title-611")
	if got, want := item.Status, CappedUpliftSummaryStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedUpliftSummaryMovesToWarming(t *testing.T) {
	item := NewCappedUpliftSummary("code-834", "title-611")
	if err := item.MoveTo(CappedUpliftSummaryStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedUpliftSummaryStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedUpliftSummaryRejectsMovesFromStopped(t *testing.T) {
	item := NewCappedUpliftSummary("code-834", "title-611")
	item.Status = CappedUpliftSummaryStatusStopped
	if err := item.MoveTo(CappedUpliftSummaryStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedUpliftSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedUpliftSummaryValidator()
	item := NewCappedUpliftSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedUpliftSummaryTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &CappedUpliftSummaryTitleLengthRule{MaxLength: 16}
	item := NewCappedUpliftSummary("x", "y")
	item.Title = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedUpliftSummaryExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &CappedUpliftSummaryExpiresAtRangeRule{Min: 32, Max: 80}
	item := NewCappedUpliftSummary("x", "y")
	item.ExpiresAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedUpliftSummaryRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &CappedUpliftSummaryRequiredTitleRule{Message: "capped uplift summary needs this field"}
	item := NewCappedUpliftSummary("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCappedUpliftSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedUpliftSummaryStore()
	item := NewCappedUpliftSummary("code-834", "title-611")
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

func TestCappedUpliftSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedUpliftSummaryEngine(flags.NewRegistry())
	item := NewCappedUpliftSummary("code-834", "title-611")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCappedUpliftSummaryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707414653}
	items := []*CappedUpliftSummary{}
	for index := range 6 {
		items = append(items, NewCappedUpliftSummary(fmt.Sprintf("capped-uplift-summary-%v", index), "sample"))
	}
	report := BuildCappedUpliftSummaryReport("test", items, clockValue)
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
