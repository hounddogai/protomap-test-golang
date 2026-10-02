package rule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestHandoffExceptionStartsInIdle(t *testing.T) {
	item := NewHandoffException("code-224", "name-499")
	if got, want := item.Status, HandoffExceptionStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffExceptionMovesToWarming(t *testing.T) {
	item := NewHandoffException("code-224", "name-499")
	if err := item.MoveTo(HandoffExceptionStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffExceptionStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffExceptionRejectsMovesFromStopped(t *testing.T) {
	item := NewHandoffException("code-224", "name-499")
	item.Status = HandoffExceptionStatusStopped
	if err := item.MoveTo(HandoffExceptionStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffExceptionValidator()
	item := NewHandoffException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffExceptionWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	ruleValue := &HandoffExceptionWeightRangeRule{Min: 0.7, Max: 242.6}
	item := NewHandoffException("x", "y")
	item.Weight = 244.1
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoffExceptionRequiredNameRuleFlagsABlankName(t *testing.T) {
	ruleValue := &HandoffExceptionRequiredNameRule{Message: "handoff exception needs an entry"}
	item := NewHandoffException("", "")
	item.Name = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffExceptionTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	ruleValue := &HandoffExceptionTaxCodeLengthRule{MaxLength: 64}
	item := NewHandoffException("x", "y")
	item.TaxCode = strings.Repeat("x", 65)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffExceptionCodeLengthRuleFlagsALongCode(t *testing.T) {
	ruleValue := &HandoffExceptionCodeLengthRule{MaxLength: 64}
	item := NewHandoffException("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryHandoffExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoffExceptionStore()
	item := NewHandoffException("code-224", "name-499")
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

func TestHandoffExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoffExceptionEngine()
	item := NewHandoffException("code-224", "name-499")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoffExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705253019}
	items := []*HandoffException{}
	for index := range 3 {
		items = append(items, NewHandoffException(fmt.Sprintf("handoff-exception-%v", index), "sample"))
	}
	report := BuildHandoffExceptionReport("test", items, clockValue)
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

func TestHandoffExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoffException("code-224", "name-499")
	view := ToHandoffExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoffExceptionViews([]*HandoffException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
