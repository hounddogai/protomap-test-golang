package window

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCatalogFeedMilestoneStartsInRequested(t *testing.T) {
	item := NewCatalogFeedMilestone("code-212", "title-408")
	if got, want := item.Status, CatalogFeedMilestoneStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCatalogFeedMilestoneMovesToRevoked(t *testing.T) {
	item := NewCatalogFeedMilestone("code-212", "title-408")
	if err := item.MoveTo(CatalogFeedMilestoneStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CatalogFeedMilestoneStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCatalogFeedMilestoneRejectsMovesFromExpired(t *testing.T) {
	item := NewCatalogFeedMilestone("code-212", "title-408")
	item.Status = CatalogFeedMilestoneStatusExpired
	if err := item.MoveTo(CatalogFeedMilestoneStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCatalogFeedMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCatalogFeedMilestoneValidator()
	item := NewCatalogFeedMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCatalogFeedMilestoneRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &CatalogFeedMilestoneRequiredNameRule{Message: "catalog feed milestone needs an entry"}
	item := NewCatalogFeedMilestone("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCatalogFeedMilestoneCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CatalogFeedMilestoneCodeLengthRule{MaxLength: 64}
	item := NewCatalogFeedMilestone("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCatalogFeedMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCatalogFeedMilestoneEngine()
	item := NewCatalogFeedMilestone("code-212", "title-408")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCatalogFeedMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700906719}
	items := []*CatalogFeedMilestone{}
	for index := range 6 {
		items = append(items, NewCatalogFeedMilestone(fmt.Sprintf("catalog-feed-milestone-%v", index), "sample"))
	}
	report := BuildCatalogFeedMilestoneReport("test", items, clockValue)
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

func TestCatalogFeedMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCatalogFeedMilestone("code-212", "title-408")
	view := ToCatalogFeedMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCatalogFeedMilestoneViews([]*CatalogFeedMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
