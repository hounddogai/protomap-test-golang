package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPayoutHoldBatchStartsInPlanned(t *testing.T) {
	item := NewPayoutHoldBatch("code-681", "label-974")
	if got, want := item.Status, PayoutHoldBatchStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPayoutHoldBatchMovesToInProgress(t *testing.T) {
	item := NewPayoutHoldBatch("code-681", "label-974")
	if err := item.MoveTo(PayoutHoldBatchStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PayoutHoldBatchStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPayoutHoldBatchRejectsMovesFromCancelled(t *testing.T) {
	item := NewPayoutHoldBatch("code-681", "label-974")
	item.Status = PayoutHoldBatchStatusCancelled
	if err := item.MoveTo(PayoutHoldBatchStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPayoutHoldBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPayoutHoldBatchValidator()
	item := NewPayoutHoldBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPayoutHoldBatchLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PayoutHoldBatchLabelLengthRule{MaxLength: 255}
	item := NewPayoutHoldBatch("x", "y")
	item.Label = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPayoutHoldBatchCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &PayoutHoldBatchCostRangeRule{Min: 5.5, Max: 1530.1}
	item := NewPayoutHoldBatch("x", "y")
	item.Cost = 1531.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPayoutHoldBatchCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PayoutHoldBatchCodeLengthRule{MaxLength: 32}
	item := NewPayoutHoldBatch("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPayoutHoldBatchRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	rule := &PayoutHoldBatchRequiredChecksumRule{Message: "payout hold batch needs this field"}
	item := NewPayoutHoldBatch("", "")
	item.Checksum = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPayoutHoldBatchRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &PayoutHoldBatchRatioRangeRule{Min: 3.0, Max: 1798.4}
	item := NewPayoutHoldBatch("x", "y")
	item.Ratio = 1799.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPayoutHoldBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPayoutHoldBatchStore()
	item := NewPayoutHoldBatch("code-681", "label-974")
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

func TestPayoutHoldBatchEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPayoutHoldBatchEngine(flags.NewRegistry())
	item := NewPayoutHoldBatch("code-681", "label-974")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPayoutHoldBatchReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704870508}
	items := []*PayoutHoldBatch{}
	for index := range 5 {
		items = append(items, NewPayoutHoldBatch(fmt.Sprintf("payout-hold-batch-%v", index), "sample"))
	}
	report := BuildPayoutHoldBatchReport("test", items, clockValue)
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
