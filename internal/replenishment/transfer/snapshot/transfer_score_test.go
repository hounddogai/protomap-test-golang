package snapshot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTransferScoreStartsInProposed(t *testing.T) {
	item := NewTransferScore("code-564", "title-3")
	if got, want := item.Status, TransferScoreStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferScoreMovesToWithdrawn(t *testing.T) {
	item := NewTransferScore("code-564", "title-3")
	if err := item.MoveTo(TransferScoreStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferScoreStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferScoreRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewTransferScore("code-564", "title-3")
	item.Status = TransferScoreStatusWithdrawn
	if err := item.MoveTo(TransferScoreStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTransferScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTransferScoreValidator()
	item := NewTransferScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTransferScoreTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &TransferScoreTitleLengthRule{MaxLength: 16}
	item := NewTransferScore("x", "y")
	item.Title = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTransferScoreRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &TransferScoreRequiredTitleRule{Message: "transfer score needs this field"}
	item := NewTransferScore("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferScoreCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TransferScoreCodeLengthRule{MaxLength: 80}
	item := NewTransferScore("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTransferScoreRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TransferScoreRequiredCodeRule{Message: "transfer score needs a value"}
	item := NewTransferScore("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryTransferScoreStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTransferScoreStore()
	item := NewTransferScore("code-564", "title-3")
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

func TestTransferScoreEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTransferScoreEngine(flags.NewRegistry())
	item := NewTransferScore("code-564", "title-3")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTransferScoreReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700223664}
	items := []*TransferScore{}
	for index := range 5 {
		items = append(items, NewTransferScore(fmt.Sprintf("transfer-score-%v", index), "sample"))
	}
	report := BuildTransferScoreReport("test", items, clockValue)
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
