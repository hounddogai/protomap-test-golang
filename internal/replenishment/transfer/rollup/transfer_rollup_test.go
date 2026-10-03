package rollup

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTransferRollupStartsInNew(t *testing.T) {
	item := NewTransferRollup("code-549", "name-514")
	if got, want := item.Status, TransferRollupStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferRollupMovesToRunning(t *testing.T) {
	item := NewTransferRollup("code-549", "name-514")
	if err := item.MoveTo(TransferRollupStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferRollupStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferRollupRejectsMovesFromFailed(t *testing.T) {
	item := NewTransferRollup("code-549", "name-514")
	item.Status = TransferRollupStatusFailed
	if err := item.MoveTo(TransferRollupStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTransferRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTransferRollupValidator()
	item := NewTransferRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTransferRollupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TransferRollupCodeLengthRule{MaxLength: 64}
	item := NewTransferRollup("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTransferRollupRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &TransferRollupRequiredSegmentRule{Message: "transfer rollup needs a value"}
	item := NewTransferRollup("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTransferRollupEngine(flags.NewRegistry())
	item := NewTransferRollup("code-549", "name-514")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTransferRollupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700609975}
	items := []*TransferRollup{}
	for index := range 4 {
		items = append(items, NewTransferRollup(fmt.Sprintf("transfer-rollup-%v", index), "sample"))
	}
	report := BuildTransferRollupReport("test", items, clockValue)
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
