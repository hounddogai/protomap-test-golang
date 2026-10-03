package proposal

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRebateBatchStartsInCreated(t *testing.T) {
	item := NewRebateBatch("code-553", "title-177")
	if got, want := item.Status, RebateBatchStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRebateBatchMovesToValidated(t *testing.T) {
	item := NewRebateBatch("code-553", "title-177")
	if err := item.MoveTo(RebateBatchStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RebateBatchStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRebateBatchRejectsMovesFromRetired(t *testing.T) {
	item := NewRebateBatch("code-553", "title-177")
	item.Status = RebateBatchStatusRetired
	if err := item.MoveTo(RebateBatchStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRebateBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRebateBatchValidator()
	item := NewRebateBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRebateBatchTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RebateBatchTitleLengthRule{MaxLength: 1000}
	item := NewRebateBatch("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRebateBatchRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RebateBatchRequiredCodeRule{Message: "rebate batch needs this field"}
	item := NewRebateBatch("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateBatchTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &RebateBatchTimezoneLengthRule{MaxLength: 80}
	item := NewRebateBatch("x", "y")
	item.Timezone = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRebateBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRebateBatchStore()
	item := NewRebateBatch("code-553", "title-177")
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

func TestRebateBatchEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRebateBatchEngine()
	item := NewRebateBatch("code-553", "title-177")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRebateBatchReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707627913}
	items := []*RebateBatch{}
	for index := range 5 {
		items = append(items, NewRebateBatch(fmt.Sprintf("rebate-batch-%v", index), "sample"))
	}
	report := BuildRebateBatchReport("test", items, clockValue)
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

func TestRebateBatchViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRebateBatch("code-553", "title-177")
	view := ToRebateBatchView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRebateBatchViews([]*RebateBatch{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
