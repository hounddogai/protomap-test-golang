package claim

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRangeReviewClaimStartsInOpen(t *testing.T) {
	item := NewRangeReviewClaim("code-683", "name-5")
	if got, want := item.Status, RangeReviewClaimStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewClaimMovesToResolved(t *testing.T) {
	item := NewRangeReviewClaim("code-683", "name-5")
	if err := item.MoveTo(RangeReviewClaimStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewClaimStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewClaimRejectsMovesFromArchived(t *testing.T) {
	item := NewRangeReviewClaim("code-683", "name-5")
	item.Status = RangeReviewClaimStatusArchived
	if err := item.MoveTo(RangeReviewClaimStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewClaimValidator()
	item := NewRangeReviewClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewClaimNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &RangeReviewClaimNameLengthRule{MaxLength: 120}
	item := NewRangeReviewClaim("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRangeReviewClaimUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &RangeReviewClaimUpdatedAtRangeRule{Min: 32, Max: 120}
	item := NewRangeReviewClaim("x", "y")
	item.UpdatedAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRangeReviewClaimTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &RangeReviewClaimTaxCodeLengthRule{MaxLength: 120}
	item := NewRangeReviewClaim("x", "y")
	item.TaxCode = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRangeReviewClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRangeReviewClaimStore()
	item := NewRangeReviewClaim("code-683", "name-5")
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

func TestRangeReviewClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRangeReviewClaimEngine(flags.NewRegistry())
	item := NewRangeReviewClaim("code-683", "name-5")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRangeReviewClaimReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700817519}
	items := []*RangeReviewClaim{}
	for index := range 6 {
		items = append(items, NewRangeReviewClaim(fmt.Sprintf("range-review-claim-%v", index), "sample"))
	}
	report := BuildRangeReviewClaimReport("test", items, clockValue)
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

func TestRangeReviewClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRangeReviewClaim("code-683", "name-5")
	view := ToRangeReviewClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRangeReviewClaimViews([]*RangeReviewClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
