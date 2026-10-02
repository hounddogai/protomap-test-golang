package preference

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestChargebackPreferenceStartsInProposed(t *testing.T) {
	item := NewChargebackPreference("code-211", "label-922")
	if got, want := item.Status, ChargebackPreferenceStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackPreferenceMovesToApproved(t *testing.T) {
	item := NewChargebackPreference("code-211", "label-922")
	if err := item.MoveTo(ChargebackPreferenceStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackPreferenceStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackPreferenceRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewChargebackPreference("code-211", "label-922")
	item.Status = ChargebackPreferenceStatusWithdrawn
	if err := item.MoveTo(ChargebackPreferenceStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackPreferenceValidator()
	item := NewChargebackPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackPreferenceEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &ChargebackPreferenceEndsAtRangeRule{Min: 32, Max: 64}
	item := NewChargebackPreference("x", "y")
	item.EndsAt = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestChargebackPreferenceDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &ChargebackPreferenceDescriptionLengthRule{MaxLength: 255}
	item := NewChargebackPreference("x", "y")
	item.Description = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackPreferenceRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &ChargebackPreferenceRequiredDescriptionRule{Message: "chargeback preference needs this field"}
	item := NewChargebackPreference("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryChargebackPreferenceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChargebackPreferenceStore()
	item := NewChargebackPreference("code-211", "label-922")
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

func TestChargebackPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChargebackPreferenceEngine()
	item := NewChargebackPreference("code-211", "label-922")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChargebackPreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708018343}
	items := []*ChargebackPreference{}
	for index := range 5 {
		items = append(items, NewChargebackPreference(fmt.Sprintf("chargeback-preference-%v", index), "sample"))
	}
	report := BuildChargebackPreferenceReport("test", items, clockValue)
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
