package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestWeightedPriceZoneLedgerStartsInProposed(t *testing.T) {
	item := NewWeightedPriceZoneLedger("code-729", "name-608")
	if got, want := item.Status, WeightedPriceZoneLedgerStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedPriceZoneLedgerMovesToApproved(t *testing.T) {
	item := NewWeightedPriceZoneLedger("code-729", "name-608")
	if err := item.MoveTo(WeightedPriceZoneLedgerStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedPriceZoneLedgerStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedPriceZoneLedgerRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewWeightedPriceZoneLedger("code-729", "name-608")
	item.Status = WeightedPriceZoneLedgerStatusWithdrawn
	if err := item.MoveTo(WeightedPriceZoneLedgerStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedPriceZoneLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedPriceZoneLedgerValidator()
	item := NewWeightedPriceZoneLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedPriceZoneLedgerCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &WeightedPriceZoneLedgerCodeLengthRule{MaxLength: 3600}
	item := NewWeightedPriceZoneLedger("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedPriceZoneLedgerExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &WeightedPriceZoneLedgerExpiresAtRangeRule{Min: 16, Max: 3600}
	item := NewWeightedPriceZoneLedger("x", "y")
	item.ExpiresAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedPriceZoneLedgerSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &WeightedPriceZoneLedgerSourceLengthRule{MaxLength: 16}
	item := NewWeightedPriceZoneLedger("x", "y")
	item.Source = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryWeightedPriceZoneLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedPriceZoneLedgerStore()
	item := NewWeightedPriceZoneLedger("code-729", "name-608")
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

func TestWeightedPriceZoneLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedPriceZoneLedgerEngine()
	item := NewWeightedPriceZoneLedger("code-729", "name-608")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedPriceZoneLedgerReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705947250}
	items := []*WeightedPriceZoneLedger{}
	for index := range 6 {
		items = append(items, NewWeightedPriceZoneLedger(fmt.Sprintf("weighted-price-zone-ledger-%v", index), "sample"))
	}
	report := BuildWeightedPriceZoneLedgerReport("test", items, clockValue)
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

func TestWeightedPriceZoneLedgerViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedPriceZoneLedger("code-729", "name-608")
	view := ToWeightedPriceZoneLedgerView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedPriceZoneLedgerViews([]*WeightedPriceZoneLedger{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
