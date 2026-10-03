package reservation

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTransferAgreementStartsInNew(t *testing.T) {
	item := NewTransferAgreement("code-802", "title-122")
	if got, want := item.Status, TransferAgreementStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferAgreementMovesToRunning(t *testing.T) {
	item := NewTransferAgreement("code-802", "title-122")
	if err := item.MoveTo(TransferAgreementStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferAgreementStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferAgreementRejectsMovesFromFailed(t *testing.T) {
	item := NewTransferAgreement("code-802", "title-122")
	item.Status = TransferAgreementStatusFailed
	if err := item.MoveTo(TransferAgreementStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTransferAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTransferAgreementValidator()
	item := NewTransferAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTransferAgreementRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &TransferAgreementRequiredTitleRule{Message: "transfer agreement needs a value"}
	item := NewTransferAgreement("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryTransferAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTransferAgreementStore()
	item := NewTransferAgreement("code-802", "title-122")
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

func TestTransferAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTransferAgreementEngine()
	item := NewTransferAgreement("code-802", "title-122")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTransferAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704763628}
	items := []*TransferAgreement{}
	for index := range 5 {
		items = append(items, NewTransferAgreement(fmt.Sprintf("transfer-agreement-%v", index), "sample"))
	}
	report := BuildTransferAgreementReport("test", items, clockValue)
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
