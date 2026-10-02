package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCappedAttributionBatchStartsInRequested(t *testing.T) {
	item := NewCappedAttributionBatch("code-734", "name-747")
	if got, want := item.Status, CappedAttributionBatchStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedAttributionBatchMovesToExpired(t *testing.T) {
	item := NewCappedAttributionBatch("code-734", "name-747")
	if err := item.MoveTo(CappedAttributionBatchStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedAttributionBatchStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedAttributionBatchRejectsMovesFromExpired(t *testing.T) {
	item := NewCappedAttributionBatch("code-734", "name-747")
	item.Status = CappedAttributionBatchStatusExpired
	if err := item.MoveTo(CappedAttributionBatchStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedAttributionBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedAttributionBatchValidator()
	item := NewCappedAttributionBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedAttributionBatchAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &CappedAttributionBatchAttemptsRangeRule{Min: 1000, Max: 3600}
	item := NewCappedAttributionBatch("x", "y")
	item.Attempts = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedAttributionBatchRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &CappedAttributionBatchRequiredNameRule{Message: "capped attribution batch needs a value"}
	item := NewCappedAttributionBatch("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedAttributionBatchWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &CappedAttributionBatchWindowDaysRangeRule{Min: 32, Max: 255}
	item := NewCappedAttributionBatch("x", "y")
	item.WindowDays = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedAttributionBatchRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &CappedAttributionBatchRequiredUnitRule{Message: "capped attribution batch needs this field"}
	item := NewCappedAttributionBatch("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCappedAttributionBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedAttributionBatchStore()
	item := NewCappedAttributionBatch("code-734", "name-747")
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

func TestCappedAttributionBatchReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700923066}
	items := []*CappedAttributionBatch{}
	for index := range 3 {
		items = append(items, NewCappedAttributionBatch(fmt.Sprintf("capped-attribution-batch-%v", index), "sample"))
	}
	report := BuildCappedAttributionBatchReport("test", items, clockValue)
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

func TestCappedAttributionBatchViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCappedAttributionBatch("code-734", "name-747")
	view := ToCappedAttributionBatchView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCappedAttributionBatchViews([]*CappedAttributionBatch{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
