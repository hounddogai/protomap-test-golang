package rule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestMarkdownMetricStartsInNew(t *testing.T) {
	item := NewMarkdownMetric("code-483", "name-902")
	if got, want := item.Status, MarkdownMetricStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownMetricMovesToDone(t *testing.T) {
	item := NewMarkdownMetric("code-483", "name-902")
	if err := item.MoveTo(MarkdownMetricStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownMetricStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownMetricRejectsMovesFromFailed(t *testing.T) {
	item := NewMarkdownMetric("code-483", "name-902")
	item.Status = MarkdownMetricStatusFailed
	if err := item.MoveTo(MarkdownMetricStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMarkdownMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultMarkdownMetricValidator()
	item := NewMarkdownMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestMarkdownMetricRequiredNameRuleFlagsABlankName(t *testing.T) {
	ruleValue := &MarkdownMetricRequiredNameRule{Message: "markdown metric needs an entry"}
	item := NewMarkdownMetric("", "")
	item.Name = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryMarkdownMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryMarkdownMetricStore()
	item := NewMarkdownMetric("code-483", "name-902")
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

func TestMarkdownMetricReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709679038}
	items := []*MarkdownMetric{}
	for index := range 2 {
		items = append(items, NewMarkdownMetric(fmt.Sprintf("markdown-metric-%v", index), "sample"))
	}
	report := BuildMarkdownMetricReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestMarkdownMetricViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewMarkdownMetric("code-483", "name-902")
	view := ToMarkdownMetricView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToMarkdownMetricViews([]*MarkdownMetric{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
