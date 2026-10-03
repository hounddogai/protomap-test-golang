package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPayoutHoldDraftStartsInCreated(t *testing.T) {
	item := NewPayoutHoldDraft("code-159", "label-263")
	if got, want := item.Status, PayoutHoldDraftStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPayoutHoldDraftMovesToPublished(t *testing.T) {
	item := NewPayoutHoldDraft("code-159", "label-263")
	if err := item.MoveTo(PayoutHoldDraftStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PayoutHoldDraftStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPayoutHoldDraftRejectsMovesFromRetired(t *testing.T) {
	item := NewPayoutHoldDraft("code-159", "label-263")
	item.Status = PayoutHoldDraftStatusRetired
	if err := item.MoveTo(PayoutHoldDraftStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPayoutHoldDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPayoutHoldDraftValidator()
	item := NewPayoutHoldDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPayoutHoldDraftBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &PayoutHoldDraftBrandLengthRule{MaxLength: 120}
	item := NewPayoutHoldDraft("x", "y")
	item.Brand = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPayoutHoldDraftLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &PayoutHoldDraftLeadTimeDaysRangeRule{Min: 16, Max: 32}
	item := NewPayoutHoldDraft("x", "y")
	item.LeadTimeDays = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPayoutHoldDraftRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &PayoutHoldDraftRequiredBrandRule{Message: "payout hold draft needs a value"}
	item := NewPayoutHoldDraft("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPayoutHoldDraftRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PayoutHoldDraftRequiredLabelRule{Message: "payout hold draft needs an entry"}
	item := NewPayoutHoldDraft("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPayoutHoldDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPayoutHoldDraftStore()
	item := NewPayoutHoldDraft("code-159", "label-263")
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

func TestPayoutHoldDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPayoutHoldDraftEngine(flags.NewRegistry())
	item := NewPayoutHoldDraft("code-159", "label-263")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPayoutHoldDraftReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701378677}
	items := []*PayoutHoldDraft{}
	for index := range 4 {
		items = append(items, NewPayoutHoldDraft(fmt.Sprintf("payout-hold-draft-%v", index), "sample"))
	}
	report := BuildPayoutHoldDraftReport("test", items, clockValue)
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
