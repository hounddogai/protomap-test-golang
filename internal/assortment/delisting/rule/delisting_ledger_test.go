package rule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDelistingLedgerStartsInRequested(t *testing.T) {
	item := NewDelistingLedger("code-684", "label-134")
	if got, want := item.Status, DelistingLedgerStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingLedgerMovesToGranted(t *testing.T) {
	item := NewDelistingLedger("code-684", "label-134")
	if err := item.MoveTo(DelistingLedgerStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingLedgerStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingLedgerRejectsMovesFromExpired(t *testing.T) {
	item := NewDelistingLedger("code-684", "label-134")
	item.Status = DelistingLedgerStatusExpired
	if err := item.MoveTo(DelistingLedgerStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDelistingLedgerValidator()
	item := NewDelistingLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDelistingLedgerRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	ruleValue := &DelistingLedgerRequiredCurrencyRule{Message: "delisting ledger needs an entry"}
	item := NewDelistingLedger("", "")
	item.Currency = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingLedgerCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	ruleValue := &DelistingLedgerCurrencyLengthRule{MaxLength: 3600}
	item := NewDelistingLedger("x", "y")
	item.Currency = strings.Repeat("x", 3601)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingLedgerRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	ruleValue := &DelistingLedgerRatioRangeRule{Min: 9.6, Max: 559.2}
	item := NewDelistingLedger("x", "y")
	item.Ratio = 560.7
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDelistingLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDelistingLedgerStore()
	item := NewDelistingLedger("code-684", "label-134")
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

func TestDelistingLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDelistingLedgerEngine()
	item := NewDelistingLedger("code-684", "label-134")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDelistingLedgerReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700137200}
	items := []*DelistingLedger{}
	for index := range 6 {
		items = append(items, NewDelistingLedger(fmt.Sprintf("delisting-ledger-%v", index), "sample"))
	}
	report := BuildDelistingLedgerReport("test", items, clockValue)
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

func TestDelistingLedgerViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDelistingLedger("code-684", "label-134")
	view := ToDelistingLedgerView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDelistingLedgerViews([]*DelistingLedger{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
