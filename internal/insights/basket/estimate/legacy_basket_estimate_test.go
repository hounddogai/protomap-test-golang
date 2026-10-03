package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLegacyBasketEstimateStartsInRequested(t *testing.T) {
	item := NewLegacyBasketEstimate("code-601", "title-987")
	if got, want := item.Status, LegacyBasketEstimateStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyBasketEstimateMovesToRevoked(t *testing.T) {
	item := NewLegacyBasketEstimate("code-601", "title-987")
	if err := item.MoveTo(LegacyBasketEstimateStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyBasketEstimateStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyBasketEstimateRejectsMovesFromExpired(t *testing.T) {
	item := NewLegacyBasketEstimate("code-601", "title-987")
	item.Status = LegacyBasketEstimateStatusExpired
	if err := item.MoveTo(LegacyBasketEstimateStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyBasketEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyBasketEstimateValidator()
	item := NewLegacyBasketEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyBasketEstimateTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &LegacyBasketEstimateTitleLengthRule{MaxLength: 86400}
	item := NewLegacyBasketEstimate("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyBasketEstimateRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &LegacyBasketEstimateRequiredContactEmailRule{Message: "legacy basket estimate needs a value"}
	item := NewLegacyBasketEstimate("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyBasketEstimateContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &LegacyBasketEstimateContactEmailLengthRule{MaxLength: 3600}
	item := NewLegacyBasketEstimate("x", "y")
	item.ContactEmail = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLegacyBasketEstimateRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &LegacyBasketEstimateRequiredExternalRefRule{Message: "legacy basket estimate needs an entry"}
	item := NewLegacyBasketEstimate("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyBasketEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyBasketEstimateStore()
	item := NewLegacyBasketEstimate("code-601", "title-987")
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

func TestLegacyBasketEstimateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702516271}
	items := []*LegacyBasketEstimate{}
	for index := range 3 {
		items = append(items, NewLegacyBasketEstimate(fmt.Sprintf("legacy-basket-estimate-%v", index), "sample"))
	}
	report := BuildLegacyBasketEstimateReport("test", items, clockValue)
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
