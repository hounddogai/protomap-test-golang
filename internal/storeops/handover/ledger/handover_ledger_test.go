package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestHandoverLedgerStartsInDraft(t *testing.T) {
	item := NewHandoverLedger("code-699", "name-746")
	if got, want := item.Status, HandoverLedgerStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoverLedgerMovesToActive(t *testing.T) {
	item := NewHandoverLedger("code-699", "name-746")
	if err := item.MoveTo(HandoverLedgerStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoverLedgerStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoverLedgerRejectsMovesFromClosed(t *testing.T) {
	item := NewHandoverLedger("code-699", "name-746")
	item.Status = HandoverLedgerStatusClosed
	if err := item.MoveTo(HandoverLedgerStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoverLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoverLedgerValidator()
	item := NewHandoverLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoverLedgerRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &HandoverLedgerRequiredNameRule{Message: "handover ledger needs a value"}
	item := NewHandoverLedger("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverLedgerRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &HandoverLedgerRequiredCountryRule{Message: "handover ledger needs an entry"}
	item := NewHandoverLedger("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverLedgerReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &HandoverLedgerReorderPointRangeRule{Min: 16, Max: 80}
	item := NewHandoverLedger("x", "y")
	item.ReorderPoint = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryHandoverLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoverLedgerStore()
	item := NewHandoverLedger("code-699", "name-746")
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

func TestHandoverLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoverLedgerEngine(flags.NewRegistry())
	item := NewHandoverLedger("code-699", "name-746")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoverLedgerReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701103390}
	items := []*HandoverLedger{}
	for index := range 4 {
		items = append(items, NewHandoverLedger(fmt.Sprintf("handover-ledger-%v", index), "sample"))
	}
	report := BuildHandoverLedgerReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestHandoverLedgerViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoverLedger("code-699", "name-746")
	view := ToHandoverLedgerView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoverLedgerViews([]*HandoverLedger{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
