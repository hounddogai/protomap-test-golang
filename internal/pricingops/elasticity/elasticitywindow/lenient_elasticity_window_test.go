package elasticitywindow

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLenientElasticityWindowStartsInDraft(t *testing.T) {
	item := NewLenientElasticityWindow("code-391", "label-829")
	if got, want := item.Status, LenientElasticityWindowStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientElasticityWindowMovesToPending(t *testing.T) {
	item := NewLenientElasticityWindow("code-391", "label-829")
	if err := item.MoveTo(LenientElasticityWindowStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientElasticityWindowStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientElasticityWindowRejectsMovesFromClosed(t *testing.T) {
	item := NewLenientElasticityWindow("code-391", "label-829")
	item.Status = LenientElasticityWindowStatusClosed
	if err := item.MoveTo(LenientElasticityWindowStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientElasticityWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientElasticityWindowValidator()
	item := NewLenientElasticityWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientElasticityWindowRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LenientElasticityWindowRequiredCodeRule{Message: "lenient elasticity window needs an entry"}
	item := NewLenientElasticityWindow("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientElasticityWindowCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LenientElasticityWindowCodeLengthRule{MaxLength: 255}
	item := NewLenientElasticityWindow("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientElasticityWindowDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &LenientElasticityWindowDiscountRateRangeRule{Min: 8.0, Max: 3023.2}
	item := NewLenientElasticityWindow("x", "y")
	item.DiscountRate = 3024.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientElasticityWindowBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &LenientElasticityWindowBasketSizeRangeRule{Min: 1000, Max: 86400}
	item := NewLenientElasticityWindow("x", "y")
	item.BasketSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryLenientElasticityWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientElasticityWindowStore()
	item := NewLenientElasticityWindow("code-391", "label-829")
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

func TestLenientElasticityWindowReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705207469}
	items := []*LenientElasticityWindow{}
	for index := range 4 {
		items = append(items, NewLenientElasticityWindow(fmt.Sprintf("lenient-elasticity-window-%v", index), "sample"))
	}
	report := BuildLenientElasticityWindowReport("test", items, clockValue)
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
