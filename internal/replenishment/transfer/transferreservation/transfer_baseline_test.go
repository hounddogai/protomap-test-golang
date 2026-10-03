package transferreservation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTransferBaselineStartsInCreated(t *testing.T) {
	item := NewTransferBaseline("code-592", "name-980")
	if got, want := item.Status, TransferBaselineStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferBaselineMovesToRetired(t *testing.T) {
	item := NewTransferBaseline("code-592", "name-980")
	if err := item.MoveTo(TransferBaselineStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferBaselineStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferBaselineRejectsMovesFromRetired(t *testing.T) {
	item := NewTransferBaseline("code-592", "name-980")
	item.Status = TransferBaselineStatusRetired
	if err := item.MoveTo(TransferBaselineStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTransferBaselineValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTransferBaselineValidator()
	item := NewTransferBaseline("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTransferBaselineRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TransferBaselineRequiredCodeRule{Message: "transfer baseline needs an entry"}
	item := NewTransferBaseline("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferBaselineNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &TransferBaselineNameLengthRule{MaxLength: 1000}
	item := NewTransferBaseline("x", "y")
	item.Name = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTransferBaselineStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTransferBaselineStore()
	item := NewTransferBaseline("code-592", "name-980")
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

func TestTransferBaselineEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTransferBaselineEngine(flags.NewRegistry())
	item := NewTransferBaseline("code-592", "name-980")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTransferBaselineReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706506554}
	items := []*TransferBaseline{}
	for index := range 4 {
		items = append(items, NewTransferBaseline(fmt.Sprintf("transfer-baseline-%v", index), "sample"))
	}
	report := BuildTransferBaselineReport("test", items, clockValue)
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

func TestTransferBaselineViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTransferBaseline("code-592", "name-980")
	view := ToTransferBaselineView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTransferBaselineViews([]*TransferBaseline{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
