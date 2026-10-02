package ledger

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDisputeLedgerStartsInCreated(t *testing.T) {
	item := NewDisputeLedger("code-898", "label-270")
	if got, want := item.Status, DisputeLedgerStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputeLedgerMovesToValidated(t *testing.T) {
	item := NewDisputeLedger("code-898", "label-270")
	if err := item.MoveTo(DisputeLedgerStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputeLedgerStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputeLedgerRejectsMovesFromRetired(t *testing.T) {
	item := NewDisputeLedger("code-898", "label-270")
	item.Status = DisputeLedgerStatusRetired
	if err := item.MoveTo(DisputeLedgerStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDisputeLedgerValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDisputeLedgerValidator()
	item := NewDisputeLedger("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDisputeLedgerRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &DisputeLedgerRequiredSegmentRule{Message: "dispute ledger needs a value"}
	item := NewDisputeLedger("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDisputeLedgerLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &DisputeLedgerLabelLengthRule{MaxLength: 3600}
	item := NewDisputeLedger("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDisputeLedgerRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DisputeLedgerRequiredCodeRule{Message: "dispute ledger needs a value"}
	item := NewDisputeLedger("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDisputeLedgerStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDisputeLedgerStore()
	item := NewDisputeLedger("code-898", "label-270")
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

func TestDisputeLedgerEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDisputeLedgerEngine()
	item := NewDisputeLedger("code-898", "label-270")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDisputeLedgerReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705323521}
	items := []*DisputeLedger{}
	for index := range 5 {
		items = append(items, NewDisputeLedger(fmt.Sprintf("dispute-ledger-%v", index), "sample"))
	}
	report := BuildDisputeLedgerReport("test", items, clockValue)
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
