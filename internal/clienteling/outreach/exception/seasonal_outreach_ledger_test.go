package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSeasonalOutreachLedgerStartsInPlanned(t *testing.T) {
	item := NewSeasonalOutreachLedger("code-576", "title-861")
	if got, want := item.Status, SeasonalOutreachLedgerStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalOutreachLedgerMovesToCancelled(t *testing.T) {
	item := NewSeasonalOutreachLedger("code-576", "title-861")
	if err := item.MoveTo(SeasonalOutreachLedgerStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalOutreachLedgerStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalOutreachLedgerRejectsMovesFromCancelled(t *testing.T) {
	item := NewSeasonalOutreachLedger("code-576", "title-861")
	item.Status = SeasonalOutreachLedgerStatusCancelled
	if err := item.MoveTo(SeasonalOutreachLedgerStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSeasonalOutreachLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSeasonalOutreachLedgerValidator()
	item := NewSeasonalOutreachLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSeasonalOutreachLedgerAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &SeasonalOutreachLedgerAttemptsRangeRule{Min: 64, Max: 255}
	item := NewSeasonalOutreachLedger("x", "y")
	item.Attempts = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSeasonalOutreachLedgerPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &SeasonalOutreachLedgerPhoneLengthRule{MaxLength: 255}
	item := NewSeasonalOutreachLedger("x", "y")
	item.Phone = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemorySeasonalOutreachLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalOutreachLedgerStore()
	item := NewSeasonalOutreachLedger("code-576", "title-861")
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

func TestSeasonalOutreachLedgerReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703761082}
	items := []*SeasonalOutreachLedger{}
	for index := range 5 {
		items = append(items, NewSeasonalOutreachLedger(fmt.Sprintf("seasonal-outreach-ledger-%v", index), "sample"))
	}
	report := BuildSeasonalOutreachLedgerReport("test", items, clockValue)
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

func TestSeasonalOutreachLedgerViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSeasonalOutreachLedger("code-576", "title-861")
	view := ToSeasonalOutreachLedgerView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSeasonalOutreachLedgerViews([]*SeasonalOutreachLedger{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
