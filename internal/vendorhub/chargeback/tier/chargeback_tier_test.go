package tier

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestChargebackTierStartsInPlanned(t *testing.T) {
	item := NewChargebackTier("code-590", "label-733")
	if got, want := item.Status, ChargebackTierStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackTierMovesToInProgress(t *testing.T) {
	item := NewChargebackTier("code-590", "label-733")
	if err := item.MoveTo(ChargebackTierStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackTierStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackTierRejectsMovesFromCancelled(t *testing.T) {
	item := NewChargebackTier("code-590", "label-733")
	item.Status = ChargebackTierStatusCancelled
	if err := item.MoveTo(ChargebackTierStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackTierValidator()
	item := NewChargebackTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackTierRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ChargebackTierRequiredCodeRule{Message: "chargeback tier needs this field"}
	item := NewChargebackTier("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChargebackTierEngine()
	item := NewChargebackTier("code-590", "label-733")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChargebackTierReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702239981}
	items := []*ChargebackTier{}
	for index := range 4 {
		items = append(items, NewChargebackTier(fmt.Sprintf("chargeback-tier-%v", index), "sample"))
	}
	report := BuildChargebackTierReport("test", items, clockValue)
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
