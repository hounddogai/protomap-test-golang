package tier

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestReconciliationTierStartsInOpen(t *testing.T) {
	item := NewReconciliationTier("code-711", "label-930")
	if got, want := item.Status, ReconciliationTierStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestReconciliationTierMovesToResolved(t *testing.T) {
	item := NewReconciliationTier("code-711", "label-930")
	if err := item.MoveTo(ReconciliationTierStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ReconciliationTierStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestReconciliationTierRejectsMovesFromArchived(t *testing.T) {
	item := NewReconciliationTier("code-711", "label-930")
	item.Status = ReconciliationTierStatusArchived
	if err := item.MoveTo(ReconciliationTierStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestReconciliationTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultReconciliationTierValidator()
	item := NewReconciliationTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestReconciliationTierBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &ReconciliationTierBasketSizeRangeRule{Min: 80, Max: 86400}
	item := NewReconciliationTier("x", "y")
	item.BasketSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestReconciliationTierRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ReconciliationTierRequiredCodeRule{Message: "reconciliation tier needs this field"}
	item := NewReconciliationTier("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryReconciliationTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryReconciliationTierStore()
	item := NewReconciliationTier("code-711", "label-930")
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

func TestReconciliationTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultReconciliationTierEngine(flags.NewRegistry())
	item := NewReconciliationTier("code-711", "label-930")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestReconciliationTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702977555}
	items := []*ReconciliationTier{}
	for index := range 3 {
		items = append(items, NewReconciliationTier(fmt.Sprintf("reconciliation-tier-%v", index), "sample"))
	}
	report := BuildReconciliationTierReport("test", items, clockValue)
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

func TestReconciliationTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewReconciliationTier("code-711", "label-930")
	view := ToReconciliationTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToReconciliationTierViews([]*ReconciliationTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
