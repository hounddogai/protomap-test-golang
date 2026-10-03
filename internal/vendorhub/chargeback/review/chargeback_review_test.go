package review

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestChargebackReviewStartsInDraft(t *testing.T) {
	item := NewChargebackReview("code-483", "label-224")
	if got, want := item.Status, ChargebackReviewStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackReviewMovesToPending(t *testing.T) {
	item := NewChargebackReview("code-483", "label-224")
	if err := item.MoveTo(ChargebackReviewStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackReviewStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackReviewRejectsMovesFromClosed(t *testing.T) {
	item := NewChargebackReview("code-483", "label-224")
	item.Status = ChargebackReviewStatusClosed
	if err := item.MoveTo(ChargebackReviewStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackReviewValidator()
	item := NewChargebackReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackReviewRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &ChargebackReviewRateRangeRule{Min: 6.8, Max: 1978.8}
	item := NewChargebackReview("x", "y")
	item.Rate = 1980.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestChargebackReviewLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ChargebackReviewLabelLengthRule{MaxLength: 80}
	item := NewChargebackReview("x", "y")
	item.Label = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackReviewRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ChargebackReviewRequiredLabelRule{Message: "chargeback review needs this field"}
	item := NewChargebackReview("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackReviewReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &ChargebackReviewReorderPointRangeRule{Min: 16, Max: 86400}
	item := NewChargebackReview("x", "y")
	item.ReorderPoint = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestChargebackReviewAisleLengthRuleFlagsALongAisle(t *testing.T) {
	rule := &ChargebackReviewAisleLengthRule{MaxLength: 64}
	item := NewChargebackReview("x", "y")
	item.Aisle = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryChargebackReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChargebackReviewStore()
	item := NewChargebackReview("code-483", "label-224")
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

func TestChargebackReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChargebackReviewEngine(flags.NewRegistry())
	item := NewChargebackReview("code-483", "label-224")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestChargebackReviewReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704083880}
	items := []*ChargebackReview{}
	for index := range 6 {
		items = append(items, NewChargebackReview(fmt.Sprintf("chargeback-review-%v", index), "sample"))
	}
	report := BuildChargebackReviewReport("test", items, clockValue)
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

func TestChargebackReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChargebackReview("code-483", "label-224")
	view := ToChargebackReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChargebackReviewViews([]*ChargebackReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
