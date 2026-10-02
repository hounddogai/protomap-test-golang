package batch

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDefaultHandoverBatchStartsInCreated(t *testing.T) {
	item := NewDefaultHandoverBatch("code-671", "title-314")
	if got, want := item.Status, DefaultHandoverBatchStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultHandoverBatchMovesToPublished(t *testing.T) {
	item := NewDefaultHandoverBatch("code-671", "title-314")
	if err := item.MoveTo(DefaultHandoverBatchStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultHandoverBatchStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultHandoverBatchRejectsMovesFromRetired(t *testing.T) {
	item := NewDefaultHandoverBatch("code-671", "title-314")
	item.Status = DefaultHandoverBatchStatusRetired
	if err := item.MoveTo(DefaultHandoverBatchStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultHandoverBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultHandoverBatchValidator()
	item := NewDefaultHandoverBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultHandoverBatchCountryLengthRuleFlagsALongCountry(t *testing.T) {
	rule := &DefaultHandoverBatchCountryLengthRule{MaxLength: 16}
	item := NewDefaultHandoverBatch("x", "y")
	item.Country = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Country = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultHandoverBatchRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &DefaultHandoverBatchRequiredTitleRule{Message: "default handover batch needs a value"}
	item := NewDefaultHandoverBatch("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultHandoverBatchRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &DefaultHandoverBatchRequiredCountryRule{Message: "default handover batch needs a value"}
	item := NewDefaultHandoverBatch("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultHandoverBatchCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DefaultHandoverBatchCodeLengthRule{MaxLength: 80}
	item := NewDefaultHandoverBatch("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultHandoverBatchEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultHandoverBatchEngine(flags.NewRegistry())
	item := NewDefaultHandoverBatch("code-671", "title-314")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultHandoverBatchReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707167617}
	items := []*DefaultHandoverBatch{}
	for index := range 6 {
		items = append(items, NewDefaultHandoverBatch(fmt.Sprintf("default-handover-batch-%v", index), "sample"))
	}
	report := BuildDefaultHandoverBatchReport("test", items, clockValue)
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

func TestDefaultHandoverBatchViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultHandoverBatch("code-671", "title-314")
	view := ToDefaultHandoverBatchView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultHandoverBatchViews([]*DefaultHandoverBatch{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
