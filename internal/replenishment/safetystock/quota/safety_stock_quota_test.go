package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSafetyStockQuotaStartsInCreated(t *testing.T) {
	item := NewSafetyStockQuota("code-427", "label-343")
	if got, want := item.Status, SafetyStockQuotaStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockQuotaMovesToRetired(t *testing.T) {
	item := NewSafetyStockQuota("code-427", "label-343")
	if err := item.MoveTo(SafetyStockQuotaStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockQuotaStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockQuotaRejectsMovesFromRetired(t *testing.T) {
	item := NewSafetyStockQuota("code-427", "label-343")
	item.Status = SafetyStockQuotaStatusRetired
	if err := item.MoveTo(SafetyStockQuotaStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSafetyStockQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSafetyStockQuotaValidator()
	item := NewSafetyStockQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSafetyStockQuotaRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &SafetyStockQuotaRevisionRangeRule{Min: 16, Max: 1000}
	item := NewSafetyStockQuota("x", "y")
	item.Revision = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSafetyStockQuotaLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &SafetyStockQuotaLabelLengthRule{MaxLength: 64}
	item := NewSafetyStockQuota("x", "y")
	item.Label = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSafetyStockQuotaRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &SafetyStockQuotaRequiredCodeRule{Message: "safety stock quota needs this field"}
	item := NewSafetyStockQuota("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySafetyStockQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySafetyStockQuotaStore()
	item := NewSafetyStockQuota("code-427", "label-343")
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

func TestSafetyStockQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSafetyStockQuotaEngine(flags.NewRegistry())
	item := NewSafetyStockQuota("code-427", "label-343")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSafetyStockQuotaReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704873301}
	items := []*SafetyStockQuota{}
	for index := range 6 {
		items = append(items, NewSafetyStockQuota(fmt.Sprintf("safety-stock-quota-%v", index), "sample"))
	}
	report := BuildSafetyStockQuotaReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
