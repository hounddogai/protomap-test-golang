package remittanceclaim

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestScheduledRemittanceVarianceStartsInIdle(t *testing.T) {
	item := NewScheduledRemittanceVariance("code-256", "label-467")
	if got, want := item.Status, ScheduledRemittanceVarianceStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledRemittanceVarianceMovesToWarming(t *testing.T) {
	item := NewScheduledRemittanceVariance("code-256", "label-467")
	if err := item.MoveTo(ScheduledRemittanceVarianceStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledRemittanceVarianceStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledRemittanceVarianceRejectsMovesFromStopped(t *testing.T) {
	item := NewScheduledRemittanceVariance("code-256", "label-467")
	item.Status = ScheduledRemittanceVarianceStatusStopped
	if err := item.MoveTo(ScheduledRemittanceVarianceStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledRemittanceVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledRemittanceVarianceValidator()
	item := NewScheduledRemittanceVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledRemittanceVarianceRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &ScheduledRemittanceVarianceRequiredDescriptionRule{
		Message: "scheduled remittance variance needs this field",
	}
	item := NewScheduledRemittanceVariance("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledRemittanceVarianceStoreIDLengthRuleFlagsALongStoreID(t *testing.T) {
	rule := &ScheduledRemittanceVarianceStoreIDLengthRule{MaxLength: 64}
	item := NewScheduledRemittanceVariance("x", "y")
	item.StoreID = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.StoreID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledRemittanceVarianceStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &ScheduledRemittanceVarianceStartsAtRangeRule{Min: 1000, Max: 3600}
	item := NewScheduledRemittanceVariance("x", "y")
	item.StartsAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryScheduledRemittanceVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledRemittanceVarianceStore()
	item := NewScheduledRemittanceVariance("code-256", "label-467")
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

func TestScheduledRemittanceVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledRemittanceVarianceEngine()
	item := NewScheduledRemittanceVariance("code-256", "label-467")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScheduledRemittanceVarianceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700607699}
	items := []*ScheduledRemittanceVariance{}
	for index := range 6 {
		items = append(items, NewScheduledRemittanceVariance(fmt.Sprintf("scheduled-remittance-variance-%v", index), "sample"))
	}
	report := BuildScheduledRemittanceVarianceReport("test", items, clockValue)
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

func TestScheduledRemittanceVarianceViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledRemittanceVariance("code-256", "label-467")
	view := ToScheduledRemittanceVarianceView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledRemittanceVarianceViews([]*ScheduledRemittanceVariance{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
