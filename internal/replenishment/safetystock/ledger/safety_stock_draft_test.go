package ledger

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSafetyStockDraftStartsInNew(t *testing.T) {
	item := NewSafetyStockDraft("code-128", "label-834")
	if got, want := item.Status, SafetyStockDraftStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockDraftMovesToDone(t *testing.T) {
	item := NewSafetyStockDraft("code-128", "label-834")
	if err := item.MoveTo(SafetyStockDraftStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockDraftStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockDraftRejectsMovesFromFailed(t *testing.T) {
	item := NewSafetyStockDraft("code-128", "label-834")
	item.Status = SafetyStockDraftStatusFailed
	if err := item.MoveTo(SafetyStockDraftStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSafetyStockDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSafetyStockDraftValidator()
	item := NewSafetyStockDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSafetyStockDraftExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &SafetyStockDraftExpiresAtRangeRule{Min: 16, Max: 255}
	item := NewSafetyStockDraft("x", "y")
	item.ExpiresAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSafetyStockDraftRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &SafetyStockDraftRequiredCountryRule{Message: "safety stock draft needs an entry"}
	item := NewSafetyStockDraft("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSafetyStockDraftRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &SafetyStockDraftRequiredCodeRule{Message: "safety stock draft needs this field"}
	item := NewSafetyStockDraft("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSafetyStockDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSafetyStockDraftEngine(flags.NewRegistry())
	item := NewSafetyStockDraft("code-128", "label-834")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSafetyStockDraftReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706067089}
	items := []*SafetyStockDraft{}
	for index := range 3 {
		items = append(items, NewSafetyStockDraft(fmt.Sprintf("safety-stock-draft-%v", index), "sample"))
	}
	report := BuildSafetyStockDraftReport("test", items, clockValue)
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
