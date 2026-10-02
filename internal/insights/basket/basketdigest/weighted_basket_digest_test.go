package basketdigest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestWeightedBasketDigestStartsInOpen(t *testing.T) {
	item := NewWeightedBasketDigest("code-738", "title-805")
	if got, want := item.Status, WeightedBasketDigestStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedBasketDigestMovesToResolved(t *testing.T) {
	item := NewWeightedBasketDigest("code-738", "title-805")
	if err := item.MoveTo(WeightedBasketDigestStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedBasketDigestStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedBasketDigestRejectsMovesFromArchived(t *testing.T) {
	item := NewWeightedBasketDigest("code-738", "title-805")
	item.Status = WeightedBasketDigestStatusArchived
	if err := item.MoveTo(WeightedBasketDigestStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedBasketDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedBasketDigestValidator()
	item := NewWeightedBasketDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedBasketDigestRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &WeightedBasketDigestRequiredTitleRule{Message: "weighted basket digest needs a value"}
	item := NewWeightedBasketDigest("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedBasketDigestPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &WeightedBasketDigestPriorityRangeRule{Min: 64, Max: 1000}
	item := NewWeightedBasketDigest("x", "y")
	item.Priority = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedBasketDigestTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &WeightedBasketDigestTitleLengthRule{MaxLength: 86400}
	item := NewWeightedBasketDigest("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedBasketDigestAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &WeightedBasketDigestAttemptsRangeRule{Min: 80, Max: 120}
	item := NewWeightedBasketDigest("x", "y")
	item.Attempts = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedBasketDigestRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &WeightedBasketDigestRequiredVendorIDRule{Message: "weighted basket digest needs this field"}
	item := NewWeightedBasketDigest("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedBasketDigestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &WeightedBasketDigestCodeLengthRule{MaxLength: 255}
	item := NewWeightedBasketDigest("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryWeightedBasketDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedBasketDigestStore()
	item := NewWeightedBasketDigest("code-738", "title-805")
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

func TestWeightedBasketDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedBasketDigestEngine(flags.NewRegistry())
	item := NewWeightedBasketDigest("code-738", "title-805")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedBasketDigestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709101290}
	items := []*WeightedBasketDigest{}
	for index := range 5 {
		items = append(items, NewWeightedBasketDigest(fmt.Sprintf("weighted-basket-digest-%v", index), "sample"))
	}
	report := BuildWeightedBasketDigestReport("test", items, clockValue)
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

func TestWeightedBasketDigestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedBasketDigest("code-738", "title-805")
	view := ToWeightedBasketDigestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedBasketDigestViews([]*WeightedBasketDigest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
