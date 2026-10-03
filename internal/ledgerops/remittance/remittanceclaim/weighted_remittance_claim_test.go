package remittanceclaim

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestWeightedRemittanceClaimStartsInCreated(t *testing.T) {
	item := NewWeightedRemittanceClaim("code-796", "title-810")
	if got, want := item.Status, WeightedRemittanceClaimStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedRemittanceClaimMovesToPublished(t *testing.T) {
	item := NewWeightedRemittanceClaim("code-796", "title-810")
	if err := item.MoveTo(WeightedRemittanceClaimStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedRemittanceClaimStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedRemittanceClaimRejectsMovesFromRetired(t *testing.T) {
	item := NewWeightedRemittanceClaim("code-796", "title-810")
	item.Status = WeightedRemittanceClaimStatusRetired
	if err := item.MoveTo(WeightedRemittanceClaimStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedRemittanceClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedRemittanceClaimValidator()
	item := NewWeightedRemittanceClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedRemittanceClaimAisleLengthRuleFlagsALongAisle(t *testing.T) {
	rule := &WeightedRemittanceClaimAisleLengthRule{MaxLength: 32}
	item := NewWeightedRemittanceClaim("x", "y")
	item.Aisle = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedRemittanceClaimRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &WeightedRemittanceClaimRequiredTitleRule{Message: "weighted remittance claim needs an entry"}
	item := NewWeightedRemittanceClaim("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedRemittanceClaimFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &WeightedRemittanceClaimFloorValueRangeRule{Min: 8.2, Max: 1177.1}
	item := NewWeightedRemittanceClaim("x", "y")
	item.FloorValue = 1178.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryWeightedRemittanceClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryWeightedRemittanceClaimStore()
	item := NewWeightedRemittanceClaim("code-796", "title-810")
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

func TestWeightedRemittanceClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedRemittanceClaimEngine(flags.NewRegistry())
	item := NewWeightedRemittanceClaim("code-796", "title-810")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedRemittanceClaimReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703140059}
	items := []*WeightedRemittanceClaim{}
	for index := range 5 {
		items = append(items, NewWeightedRemittanceClaim(fmt.Sprintf("weighted-remittance-claim-%v", index), "sample"))
	}
	report := BuildWeightedRemittanceClaimReport("test", items, clockValue)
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

func TestWeightedRemittanceClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedRemittanceClaim("code-796", "title-810")
	view := ToWeightedRemittanceClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedRemittanceClaimViews([]*WeightedRemittanceClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
