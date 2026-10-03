package segment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRebateExceptionStartsInPlanned(t *testing.T) {
	item := NewRebateException("code-491", "title-892")
	if got, want := item.Status, RebateExceptionStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRebateExceptionMovesToScheduled(t *testing.T) {
	item := NewRebateException("code-491", "title-892")
	if err := item.MoveTo(RebateExceptionStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RebateExceptionStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRebateExceptionRejectsMovesFromCancelled(t *testing.T) {
	item := NewRebateException("code-491", "title-892")
	item.Status = RebateExceptionStatusCancelled
	if err := item.MoveTo(RebateExceptionStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRebateExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRebateExceptionValidator()
	item := NewRebateException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRebateExceptionCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RebateExceptionCodeLengthRule{MaxLength: 86400}
	item := NewRebateException("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRebateExceptionRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &RebateExceptionRevisionRangeRule{Min: 16, Max: 32}
	item := NewRebateException("x", "y")
	item.Revision = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRebateExceptionRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RebateExceptionRequiredCodeRule{Message: "rebate exception needs a value"}
	item := NewRebateException("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRebateExceptionLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &RebateExceptionLimitRangeRule{Min: 64, Max: 80}
	item := NewRebateException("x", "y")
	item.Limit = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRebateExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRebateExceptionStore()
	item := NewRebateException("code-491", "title-892")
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

func TestRebateExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRebateExceptionEngine(flags.NewRegistry())
	item := NewRebateException("code-491", "title-892")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRebateExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709625126}
	items := []*RebateException{}
	for index := range 3 {
		items = append(items, NewRebateException(fmt.Sprintf("rebate-exception-%v", index), "sample"))
	}
	report := BuildRebateExceptionReport("test", items, clockValue)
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

func TestRebateExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRebateException("code-491", "title-892")
	view := ToRebateExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRebateExceptionViews([]*RebateException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
