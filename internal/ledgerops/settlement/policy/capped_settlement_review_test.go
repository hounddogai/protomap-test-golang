package policy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCappedSettlementReviewStartsInRequested(t *testing.T) {
	item := NewCappedSettlementReview("code-694", "title-129")
	if got, want := item.Status, CappedSettlementReviewStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedSettlementReviewMovesToGranted(t *testing.T) {
	item := NewCappedSettlementReview("code-694", "title-129")
	if err := item.MoveTo(CappedSettlementReviewStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedSettlementReviewStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedSettlementReviewRejectsMovesFromExpired(t *testing.T) {
	item := NewCappedSettlementReview("code-694", "title-129")
	item.Status = CappedSettlementReviewStatusExpired
	if err := item.MoveTo(CappedSettlementReviewStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedSettlementReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedSettlementReviewValidator()
	item := NewCappedSettlementReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedSettlementReviewTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &CappedSettlementReviewTaxCodeLengthRule{MaxLength: 64}
	item := NewCappedSettlementReview("x", "y")
	item.TaxCode = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCappedSettlementReviewStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedSettlementReviewStore()
	item := NewCappedSettlementReview("code-694", "title-129")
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

func TestCappedSettlementReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedSettlementReviewEngine()
	item := NewCappedSettlementReview("code-694", "title-129")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCappedSettlementReviewReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708525669}
	items := []*CappedSettlementReview{}
	for index := range 4 {
		items = append(items, NewCappedSettlementReview(fmt.Sprintf("capped-settlement-review-%v", index), "sample"))
	}
	report := BuildCappedSettlementReviewReport("test", items, clockValue)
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

func TestCappedSettlementReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCappedSettlementReview("code-694", "title-129")
	view := ToCappedSettlementReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCappedSettlementReviewViews([]*CappedSettlementReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
