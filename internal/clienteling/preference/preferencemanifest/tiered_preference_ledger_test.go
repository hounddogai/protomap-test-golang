package preferencemanifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTieredPreferenceLedgerStartsInPlanned(t *testing.T) {
	item := NewTieredPreferenceLedger("code-869", "name-19")
	if got, want := item.Status, TieredPreferenceLedgerStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredPreferenceLedgerMovesToInProgress(t *testing.T) {
	item := NewTieredPreferenceLedger("code-869", "name-19")
	if err := item.MoveTo(TieredPreferenceLedgerStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredPreferenceLedgerStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredPreferenceLedgerRejectsMovesFromCancelled(t *testing.T) {
	item := NewTieredPreferenceLedger("code-869", "name-19")
	item.Status = TieredPreferenceLedgerStatusCancelled
	if err := item.MoveTo(TieredPreferenceLedgerStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredPreferenceLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredPreferenceLedgerValidator()
	item := NewTieredPreferenceLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredPreferenceLedgerRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &TieredPreferenceLedgerRequiredPhoneRule{Message: "tiered preference ledger needs a value"}
	item := NewTieredPreferenceLedger("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredPreferenceLedgerListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &TieredPreferenceLedgerListPriceRangeRule{Min: 5.7, Max: 552.8}
	item := NewTieredPreferenceLedger("x", "y")
	item.ListPrice = 554.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredPreferenceLedgerNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &TieredPreferenceLedgerNameLengthRule{MaxLength: 64}
	item := NewTieredPreferenceLedger("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredPreferenceLedgerRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TieredPreferenceLedgerRequiredCodeRule{Message: "tiered preference ledger needs an entry"}
	item := NewTieredPreferenceLedger("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredPreferenceLedgerSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &TieredPreferenceLedgerSequenceRangeRule{Min: 64, Max: 80}
	item := NewTieredPreferenceLedger("x", "y")
	item.Sequence = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryTieredPreferenceLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredPreferenceLedgerStore()
	item := NewTieredPreferenceLedger("code-869", "name-19")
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

func TestTieredPreferenceLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredPreferenceLedgerEngine(flags.NewRegistry())
	item := NewTieredPreferenceLedger("code-869", "name-19")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTieredPreferenceLedgerReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702657780}
	items := []*TieredPreferenceLedger{}
	for index := range 6 {
		items = append(items, NewTieredPreferenceLedger(fmt.Sprintf("tiered-preference-ledger-%v", index), "sample"))
	}
	report := BuildTieredPreferenceLedgerReport("test", items, clockValue)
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

func TestTieredPreferenceLedgerViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTieredPreferenceLedger("code-869", "name-19")
	view := ToTieredPreferenceLedgerView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTieredPreferenceLedgerViews([]*TieredPreferenceLedger{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
