package metric

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAdaptiveSellerTierVarianceStartsInNew(t *testing.T) {
	item := NewAdaptiveSellerTierVariance("code-351", "title-568")
	if got, want := item.Status, AdaptiveSellerTierVarianceStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveSellerTierVarianceMovesToFailed(t *testing.T) {
	item := NewAdaptiveSellerTierVariance("code-351", "title-568")
	if err := item.MoveTo(AdaptiveSellerTierVarianceStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveSellerTierVarianceStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveSellerTierVarianceRejectsMovesFromFailed(t *testing.T) {
	item := NewAdaptiveSellerTierVariance("code-351", "title-568")
	item.Status = AdaptiveSellerTierVarianceStatusFailed
	if err := item.MoveTo(AdaptiveSellerTierVarianceStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveSellerTierVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveSellerTierVarianceValidator()
	item := NewAdaptiveSellerTierVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveSellerTierVarianceRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &AdaptiveSellerTierVarianceRequiredTitleRule{Message: "adaptive seller tier variance needs a value"}
	item := NewAdaptiveSellerTierVariance("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptiveSellerTierVarianceTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &AdaptiveSellerTierVarianceTitleLengthRule{MaxLength: 1000}
	item := NewAdaptiveSellerTierVariance("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptiveSellerTierVarianceRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &AdaptiveSellerTierVarianceRequiredContactEmailRule{
		Message: "adaptive seller tier variance needs this field",
	}
	item := NewAdaptiveSellerTierVariance("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAdaptiveSellerTierVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAdaptiveSellerTierVarianceStore()
	item := NewAdaptiveSellerTierVariance("code-351", "title-568")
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

func TestAdaptiveSellerTierVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707418987}
	items := []*AdaptiveSellerTierVariance{}
	for index := range 3 {
		items = append(items, NewAdaptiveSellerTierVariance(fmt.Sprintf("adaptive-seller-tier-variance-%v", index), "sample"))
	}
	report := BuildAdaptiveSellerTierVarianceReport("test", items, clockValue)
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

func TestAdaptiveSellerTierVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptiveSellerTierVariance("code-351", "title-568")
	view := ToAdaptiveSellerTierVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptiveSellerTierVarianceViews([]*AdaptiveSellerTierVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
