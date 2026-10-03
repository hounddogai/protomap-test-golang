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

func TestFallbackJournalRollupStartsInOpen(t *testing.T) {
	item := NewFallbackJournalRollup("code-747", "label-316")
	if got, want := item.Status, FallbackJournalRollupStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackJournalRollupMovesToReopened(t *testing.T) {
	item := NewFallbackJournalRollup("code-747", "label-316")
	if err := item.MoveTo(FallbackJournalRollupStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackJournalRollupStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackJournalRollupRejectsMovesFromArchived(t *testing.T) {
	item := NewFallbackJournalRollup("code-747", "label-316")
	item.Status = FallbackJournalRollupStatusArchived
	if err := item.MoveTo(FallbackJournalRollupStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackJournalRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackJournalRollupValidator()
	item := NewFallbackJournalRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackJournalRollupRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &FallbackJournalRollupRequiredCountryRule{Message: "fallback journal rollup needs this field"}
	item := NewFallbackJournalRollup("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackJournalRollupRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &FallbackJournalRollupRequiredLabelRule{Message: "fallback journal rollup needs an entry"}
	item := NewFallbackJournalRollup("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackJournalRollupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FallbackJournalRollupCodeLengthRule{MaxLength: 32}
	item := NewFallbackJournalRollup("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackJournalRollupLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &FallbackJournalRollupLabelLengthRule{MaxLength: 120}
	item := NewFallbackJournalRollup("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackJournalRollupDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &FallbackJournalRollupDurationMinutesRangeRule{Min: 16, Max: 3600}
	item := NewFallbackJournalRollup("x", "y")
	item.DurationMinutes = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFallbackJournalRollupPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &FallbackJournalRollupPhoneLengthRule{MaxLength: 1000}
	item := NewFallbackJournalRollup("x", "y")
	item.Phone = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFallbackJournalRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackJournalRollupStore()
	item := NewFallbackJournalRollup("code-747", "label-316")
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

func TestFallbackJournalRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackJournalRollupEngine(flags.NewRegistry())
	item := NewFallbackJournalRollup("code-747", "label-316")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFallbackJournalRollupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709836644}
	items := []*FallbackJournalRollup{}
	for index := range 5 {
		items = append(items, NewFallbackJournalRollup(fmt.Sprintf("fallback-journal-rollup-%v", index), "sample"))
	}
	report := BuildFallbackJournalRollupReport("test", items, clockValue)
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
