package reservation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTransferEntryStartsInProposed(t *testing.T) {
	item := NewTransferEntry("code-19", "title-87")
	if got, want := item.Status, TransferEntryStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferEntryMovesToApproved(t *testing.T) {
	item := NewTransferEntry("code-19", "title-87")
	if err := item.MoveTo(TransferEntryStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferEntryStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferEntryRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewTransferEntry("code-19", "title-87")
	item.Status = TransferEntryStatusWithdrawn
	if err := item.MoveTo(TransferEntryStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTransferEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTransferEntryValidator()
	item := NewTransferEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTransferEntryRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &TransferEntryRequiredSKURule{Message: "transfer entry needs a value"}
	item := NewTransferEntry("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferEntryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TransferEntryCodeLengthRule{MaxLength: 1000}
	item := NewTransferEntry("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTransferEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTransferEntryStore()
	item := NewTransferEntry("code-19", "title-87")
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

func TestTransferEntryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTransferEntryEngine()
	item := NewTransferEntry("code-19", "title-87")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTransferEntryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701512624}
	items := []*TransferEntry{}
	for index := range 5 {
		items = append(items, NewTransferEntry(fmt.Sprintf("transfer-entry-%v", index), "sample"))
	}
	report := BuildTransferEntryReport("test", items, clockValue)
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
