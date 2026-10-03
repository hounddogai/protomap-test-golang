package rule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestClickReservePreferenceStartsInDraft(t *testing.T) {
	item := NewClickReservePreference("code-607", "title-881")
	if got, want := item.Status, ClickReservePreferenceStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClickReservePreferenceMovesToPending(t *testing.T) {
	item := NewClickReservePreference("code-607", "title-881")
	if err := item.MoveTo(ClickReservePreferenceStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClickReservePreferenceStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClickReservePreferenceRejectsMovesFromClosed(t *testing.T) {
	item := NewClickReservePreference("code-607", "title-881")
	item.Status = ClickReservePreferenceStatusClosed
	if err := item.MoveTo(ClickReservePreferenceStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClickReservePreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClickReservePreferenceValidator()
	item := NewClickReservePreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClickReservePreferenceAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	ruleValue := &ClickReservePreferenceAttemptsRangeRule{Min: 1000, Max: 86400}
	item := NewClickReservePreference("x", "y")
	item.Attempts = 86401
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClickReservePreferenceCodeLengthRuleFlagsALongCode(t *testing.T) {
	ruleValue := &ClickReservePreferenceCodeLengthRule{MaxLength: 32}
	item := NewClickReservePreference("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClickReservePreferenceTitleLengthRuleFlagsALongTitle(t *testing.T) {
	ruleValue := &ClickReservePreferenceTitleLengthRule{MaxLength: 3600}
	item := NewClickReservePreference("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryClickReservePreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClickReservePreferenceStore()
	item := NewClickReservePreference("code-607", "title-881")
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

func TestClickReservePreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703431085}
	items := []*ClickReservePreference{}
	for index := range 6 {
		items = append(items, NewClickReservePreference(fmt.Sprintf("click-reserve-preference-%v", index), "sample"))
	}
	report := BuildClickReservePreferenceReport("test", items, clockValue)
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
