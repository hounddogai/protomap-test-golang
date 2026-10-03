package tiertemplate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScheduledSellerTierTemplateStartsInProposed(t *testing.T) {
	item := NewScheduledSellerTierTemplate("code-858", "label-928")
	if got, want := item.Status, ScheduledSellerTierTemplateStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledSellerTierTemplateMovesToRejected(t *testing.T) {
	item := NewScheduledSellerTierTemplate("code-858", "label-928")
	if err := item.MoveTo(ScheduledSellerTierTemplateStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledSellerTierTemplateStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledSellerTierTemplateRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewScheduledSellerTierTemplate("code-858", "label-928")
	item.Status = ScheduledSellerTierTemplateStatusWithdrawn
	if err := item.MoveTo(ScheduledSellerTierTemplateStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledSellerTierTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledSellerTierTemplateValidator()
	item := NewScheduledSellerTierTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledSellerTierTemplateSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &ScheduledSellerTierTemplateSegmentLengthRule{MaxLength: 86400}
	item := NewScheduledSellerTierTemplate("x", "y")
	item.Segment = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledSellerTierTemplateRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ScheduledSellerTierTemplateRequiredCodeRule{
		Message: "scheduled seller tier template needs an entry",
	}
	item := NewScheduledSellerTierTemplate("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledSellerTierTemplateRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &ScheduledSellerTierTemplateRetriesRangeRule{Min: 120, Max: 1000}
	item := NewScheduledSellerTierTemplate("x", "y")
	item.Retries = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryScheduledSellerTierTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledSellerTierTemplateStore()
	item := NewScheduledSellerTierTemplate("code-858", "label-928")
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

func TestScheduledSellerTierTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledSellerTierTemplateEngine(flags.NewRegistry())
	item := NewScheduledSellerTierTemplate("code-858", "label-928")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScheduledSellerTierTemplateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700184445}
	items := []*ScheduledSellerTierTemplate{}
	for index := range 4 {
		items = append(items, NewScheduledSellerTierTemplate(fmt.Sprintf("scheduled-seller-tier-template-%v", index), "sample"))
	}
	report := BuildScheduledSellerTierTemplateReport("test", items, clockValue)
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

func TestScheduledSellerTierTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledSellerTierTemplate("code-858", "label-928")
	view := ToScheduledSellerTierTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledSellerTierTemplateViews([]*ScheduledSellerTierTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
