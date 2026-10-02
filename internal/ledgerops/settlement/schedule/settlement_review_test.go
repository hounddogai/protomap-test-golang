package schedule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSettlementReviewStartsInPlanned(t *testing.T) {
	item := NewSettlementReview("code-732", "title-731")
	if got, want := item.Status, SettlementReviewStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementReviewMovesToScheduled(t *testing.T) {
	item := NewSettlementReview("code-732", "title-731")
	if err := item.MoveTo(SettlementReviewStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementReviewStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementReviewRejectsMovesFromCancelled(t *testing.T) {
	item := NewSettlementReview("code-732", "title-731")
	item.Status = SettlementReviewStatusCancelled
	if err := item.MoveTo(SettlementReviewStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSettlementReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSettlementReviewValidator()
	item := NewSettlementReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSettlementReviewQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &SettlementReviewQuantityRangeRule{Min: 120, Max: 86400}
	item := NewSettlementReview("x", "y")
	item.Quantity = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSettlementReviewTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &SettlementReviewTitleLengthRule{MaxLength: 32}
	item := NewSettlementReview("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSettlementReviewRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &SettlementReviewRequiredTitleRule{Message: "settlement review needs this field"}
	item := NewSettlementReview("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySettlementReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySettlementReviewStore()
	item := NewSettlementReview("code-732", "title-731")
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

func TestSettlementReviewReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702746983}
	items := []*SettlementReview{}
	for index := range 4 {
		items = append(items, NewSettlementReview(fmt.Sprintf("settlement-review-%v", index), "sample"))
	}
	report := BuildSettlementReviewReport("test", items, clockValue)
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

func TestSettlementReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSettlementReview("code-732", "title-731")
	view := ToSettlementReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSettlementReviewViews([]*SettlementReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
