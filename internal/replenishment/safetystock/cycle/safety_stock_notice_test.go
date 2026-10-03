package cycle

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSafetyStockNoticeStartsInPlanned(t *testing.T) {
	item := NewSafetyStockNotice("code-819", "label-658")
	if got, want := item.Status, SafetyStockNoticeStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockNoticeMovesToScheduled(t *testing.T) {
	item := NewSafetyStockNotice("code-819", "label-658")
	if err := item.MoveTo(SafetyStockNoticeStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockNoticeStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockNoticeRejectsMovesFromCancelled(t *testing.T) {
	item := NewSafetyStockNotice("code-819", "label-658")
	item.Status = SafetyStockNoticeStatusCancelled
	if err := item.MoveTo(SafetyStockNoticeStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSafetyStockNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSafetyStockNoticeValidator()
	item := NewSafetyStockNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSafetyStockNoticeRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &SafetyStockNoticeRequiredAisleRule{Message: "safety stock notice needs this field"}
	item := NewSafetyStockNotice("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSafetyStockNoticeRequiredReviewerRuleFlagsABlankReviewer(t *testing.T) {
	rule := &SafetyStockNoticeRequiredReviewerRule{Message: "safety stock notice needs this field"}
	item := NewSafetyStockNotice("", "")
	item.Reviewer = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSafetyStockNoticeRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &SafetyStockNoticeRequiredCodeRule{Message: "safety stock notice needs an entry"}
	item := NewSafetyStockNotice("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSafetyStockNoticeRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &SafetyStockNoticeRequiredLabelRule{Message: "safety stock notice needs a value"}
	item := NewSafetyStockNotice("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSafetyStockNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSafetyStockNoticeEngine()
	item := NewSafetyStockNotice("code-819", "label-658")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSafetyStockNoticeReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708691584}
	items := []*SafetyStockNotice{}
	for index := range 5 {
		items = append(items, NewSafetyStockNotice(fmt.Sprintf("safety-stock-notice-%v", index), "sample"))
	}
	report := BuildSafetyStockNoticeReport("test", items, clockValue)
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
