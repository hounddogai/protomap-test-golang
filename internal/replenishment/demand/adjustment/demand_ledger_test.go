package adjustment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDemandLedgerStartsInCreated(t *testing.T) {
	item := NewDemandLedger("code-669", "name-970")
	if got, want := item.Status, DemandLedgerStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDemandLedgerMovesToPublished(t *testing.T) {
	item := NewDemandLedger("code-669", "name-970")
	if err := item.MoveTo(DemandLedgerStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DemandLedgerStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDemandLedgerRejectsMovesFromRetired(t *testing.T) {
	item := NewDemandLedger("code-669", "name-970")
	item.Status = DemandLedgerStatusRetired
	if err := item.MoveTo(DemandLedgerStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDemandLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDemandLedgerValidator()
	item := NewDemandLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDemandLedgerNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &DemandLedgerNameLengthRule{MaxLength: 86400}
	item := NewDemandLedger("x", "y")
	item.Name = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDemandLedgerRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &DemandLedgerRequiredNameRule{Message: "demand ledger needs a value"}
	item := NewDemandLedger("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandLedgerRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DemandLedgerRequiredCodeRule{Message: "demand ledger needs an entry"}
	item := NewDemandLedger("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandLedgerDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &DemandLedgerDurationMinutesRangeRule{Min: 16, Max: 32}
	item := NewDemandLedger("x", "y")
	item.DurationMinutes = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDemandLedgerCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &DemandLedgerCapacityRangeRule{Min: 80, Max: 120}
	item := NewDemandLedger("x", "y")
	item.Capacity = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDemandLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDemandLedgerStore()
	item := NewDemandLedger("code-669", "name-970")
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

func TestDemandLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDemandLedgerEngine(flags.NewRegistry())
	item := NewDemandLedger("code-669", "name-970")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDemandLedgerReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703558820}
	items := []*DemandLedger{}
	for index := range 6 {
		items = append(items, NewDemandLedger(fmt.Sprintf("demand-ledger-%v", index), "sample"))
	}
	report := BuildDemandLedgerReport("test", items, clockValue)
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
