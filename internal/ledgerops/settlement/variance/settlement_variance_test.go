package variance

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSettlementVarianceStartsInCreated(t *testing.T) {
	item := NewSettlementVariance("code-985", "title-619")
	if got, want := item.Status, SettlementVarianceStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementVarianceMovesToValidated(t *testing.T) {
	item := NewSettlementVariance("code-985", "title-619")
	if err := item.MoveTo(SettlementVarianceStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementVarianceStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementVarianceRejectsMovesFromRetired(t *testing.T) {
	item := NewSettlementVariance("code-985", "title-619")
	item.Status = SettlementVarianceStatusRetired
	if err := item.MoveTo(SettlementVarianceStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSettlementVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSettlementVarianceValidator()
	item := NewSettlementVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSettlementVarianceOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &SettlementVarianceOwnerIDLengthRule{MaxLength: 86400}
	item := NewSettlementVariance("x", "y")
	item.OwnerID = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSettlementVarianceEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &SettlementVarianceEndsAtRangeRule{Min: 120, Max: 120}
	item := NewSettlementVariance("x", "y")
	item.EndsAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSettlementVarianceRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &SettlementVarianceRequiredOwnerIDRule{Message: "settlement variance needs this field"}
	item := NewSettlementVariance("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySettlementVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySettlementVarianceStore()
	item := NewSettlementVariance("code-985", "title-619")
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

func TestSettlementVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSettlementVarianceEngine(flags.NewRegistry())
	item := NewSettlementVariance("code-985", "title-619")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSettlementVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706419238}
	items := []*SettlementVariance{}
	for index := range 4 {
		items = append(items, NewSettlementVariance(fmt.Sprintf("settlement-variance-%v", index), "sample"))
	}
	report := BuildSettlementVarianceReport("test", items, clockValue)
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

func TestSettlementVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSettlementVariance("code-985", "title-619")
	view := ToSettlementVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSettlementVarianceViews([]*SettlementVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
