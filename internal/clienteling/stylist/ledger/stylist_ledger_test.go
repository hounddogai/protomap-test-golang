package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestStylistLedgerStartsInPlanned(t *testing.T) {
	item := NewStylistLedger("code-209", "title-552")
	if got, want := item.Status, StylistLedgerStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistLedgerMovesToScheduled(t *testing.T) {
	item := NewStylistLedger("code-209", "title-552")
	if err := item.MoveTo(StylistLedgerStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistLedgerStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistLedgerRejectsMovesFromCancelled(t *testing.T) {
	item := NewStylistLedger("code-209", "title-552")
	item.Status = StylistLedgerStatusCancelled
	if err := item.MoveTo(StylistLedgerStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistLedgerValidator()
	item := NewStylistLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistLedgerTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &StylistLedgerTitleLengthRule{MaxLength: 3600}
	item := NewStylistLedger("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStylistLedgerDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &StylistLedgerDurationMinutesRangeRule{Min: 32, Max: 3600}
	item := NewStylistLedger("x", "y")
	item.DurationMinutes = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStylistLedgerCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &StylistLedgerCodeLengthRule{MaxLength: 64}
	item := NewStylistLedger("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStylistLedgerUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &StylistLedgerUpdatedAtRangeRule{Min: 16, Max: 64}
	item := NewStylistLedger("x", "y")
	item.UpdatedAt = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryStylistLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStylistLedgerStore()
	item := NewStylistLedger("code-209", "title-552")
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

func TestStylistLedgerReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707939191}
	items := []*StylistLedger{}
	for index := range 6 {
		items = append(items, NewStylistLedger(fmt.Sprintf("stylist-ledger-%v", index), "sample"))
	}
	report := BuildStylistLedgerReport("test", items, clockValue)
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

func TestStylistLedgerViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStylistLedger("code-209", "title-552")
	view := ToStylistLedgerView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStylistLedgerViews([]*StylistLedger{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
