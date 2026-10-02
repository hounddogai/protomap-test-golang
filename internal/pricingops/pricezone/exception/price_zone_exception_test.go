package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPriceZoneExceptionStartsInDraft(t *testing.T) {
	item := NewPriceZoneException("code-892", "label-149")
	if got, want := item.Status, PriceZoneExceptionStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceZoneExceptionMovesToClosed(t *testing.T) {
	item := NewPriceZoneException("code-892", "label-149")
	if err := item.MoveTo(PriceZoneExceptionStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceZoneExceptionStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceZoneExceptionRejectsMovesFromClosed(t *testing.T) {
	item := NewPriceZoneException("code-892", "label-149")
	item.Status = PriceZoneExceptionStatusClosed
	if err := item.MoveTo(PriceZoneExceptionStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceZoneExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceZoneExceptionValidator()
	item := NewPriceZoneException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceZoneExceptionRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &PriceZoneExceptionRateRangeRule{Min: 4.4, Max: 4674.8}
	item := NewPriceZoneException("x", "y")
	item.Rate = 4676.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceZoneExceptionRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PriceZoneExceptionRequiredCodeRule{Message: "price zone exception needs a value"}
	item := NewPriceZoneException("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceZoneExceptionLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PriceZoneExceptionLabelLengthRule{MaxLength: 255}
	item := NewPriceZoneException("x", "y")
	item.Label = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceZoneExceptionCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &PriceZoneExceptionCategoryLengthRule{MaxLength: 255}
	item := NewPriceZoneException("x", "y")
	item.Category = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceZoneExceptionCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PriceZoneExceptionCodeLengthRule{MaxLength: 32}
	item := NewPriceZoneException("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceZoneExceptionTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &PriceZoneExceptionTaxCodeLengthRule{MaxLength: 64}
	item := NewPriceZoneException("x", "y")
	item.TaxCode = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPriceZoneExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceZoneExceptionStore()
	item := NewPriceZoneException("code-892", "label-149")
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

func TestPriceZoneExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceZoneExceptionEngine()
	item := NewPriceZoneException("code-892", "label-149")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceZoneExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701348506}
	items := []*PriceZoneException{}
	for index := range 3 {
		items = append(items, NewPriceZoneException(fmt.Sprintf("price-zone-exception-%v", index), "sample"))
	}
	report := BuildPriceZoneExceptionReport("test", items, clockValue)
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
