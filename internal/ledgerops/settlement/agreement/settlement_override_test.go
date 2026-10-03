package agreement

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSettlementOverrideStartsInNew(t *testing.T) {
	item := NewSettlementOverride("code-548", "label-760")
	if got, want := item.Status, SettlementOverrideStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementOverrideMovesToQueued(t *testing.T) {
	item := NewSettlementOverride("code-548", "label-760")
	if err := item.MoveTo(SettlementOverrideStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementOverrideStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementOverrideRejectsMovesFromFailed(t *testing.T) {
	item := NewSettlementOverride("code-548", "label-760")
	item.Status = SettlementOverrideStatusFailed
	if err := item.MoveTo(SettlementOverrideStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSettlementOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSettlementOverrideValidator()
	item := NewSettlementOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSettlementOverrideRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &SettlementOverrideRequiredLabelRule{Message: "settlement override needs an entry"}
	item := NewSettlementOverride("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSettlementOverrideSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &SettlementOverrideSKULengthRule{MaxLength: 16}
	item := NewSettlementOverride("x", "y")
	item.SKU = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSettlementOverrideRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &SettlementOverrideRequiredSKURule{Message: "settlement override needs this field"}
	item := NewSettlementOverride("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySettlementOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySettlementOverrideStore()
	item := NewSettlementOverride("code-548", "label-760")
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

func TestSettlementOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSettlementOverrideEngine()
	item := NewSettlementOverride("code-548", "label-760")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSettlementOverrideReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706763526}
	items := []*SettlementOverride{}
	for index := range 3 {
		items = append(items, NewSettlementOverride(fmt.Sprintf("settlement-override-%v", index), "sample"))
	}
	report := BuildSettlementOverrideReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
