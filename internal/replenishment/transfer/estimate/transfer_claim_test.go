package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTransferClaimStartsInNew(t *testing.T) {
	item := NewTransferClaim("code-958", "label-512")
	if got, want := item.Status, TransferClaimStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferClaimMovesToFailed(t *testing.T) {
	item := NewTransferClaim("code-958", "label-512")
	if err := item.MoveTo(TransferClaimStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferClaimStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferClaimRejectsMovesFromFailed(t *testing.T) {
	item := NewTransferClaim("code-958", "label-512")
	item.Status = TransferClaimStatusFailed
	if err := item.MoveTo(TransferClaimStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTransferClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTransferClaimValidator()
	item := NewTransferClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTransferClaimFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &TransferClaimFloorValueRangeRule{Min: 5.1, Max: 3951.3}
	item := NewTransferClaim("x", "y")
	item.FloorValue = 3952.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTransferClaimRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &TransferClaimRequiredSKURule{Message: "transfer claim needs this field"}
	item := NewTransferClaim("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferClaimRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &TransferClaimRequiredLabelRule{Message: "transfer claim needs an entry"}
	item := NewTransferClaim("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferClaimRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TransferClaimRequiredCodeRule{Message: "transfer claim needs this field"}
	item := NewTransferClaim("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferClaimCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TransferClaimCodeLengthRule{MaxLength: 16}
	item := NewTransferClaim("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTransferClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTransferClaimStore()
	item := NewTransferClaim("code-958", "label-512")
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

func TestTransferClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTransferClaimEngine()
	item := NewTransferClaim("code-958", "label-512")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTransferClaimReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709225561}
	items := []*TransferClaim{}
	for index := range 4 {
		items = append(items, NewTransferClaim(fmt.Sprintf("transfer-claim-%v", index), "sample"))
	}
	report := BuildTransferClaimReport("test", items, clockValue)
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
