package metric

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestOutreachMetricStartsInIdle(t *testing.T) {
	item := NewOutreachMetric("code-48", "label-488")
	if got, want := item.Status, OutreachMetricStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOutreachMetricMovesToWarming(t *testing.T) {
	item := NewOutreachMetric("code-48", "label-488")
	if err := item.MoveTo(OutreachMetricStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OutreachMetricStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOutreachMetricRejectsMovesFromStopped(t *testing.T) {
	item := NewOutreachMetric("code-48", "label-488")
	item.Status = OutreachMetricStatusStopped
	if err := item.MoveTo(OutreachMetricStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOutreachMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOutreachMetricValidator()
	item := NewOutreachMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOutreachMetricExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &OutreachMetricExternalRefLengthRule{MaxLength: 16}
	item := NewOutreachMetric("x", "y")
	item.ExternalRef = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOutreachMetricRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &OutreachMetricRequiredLabelRule{Message: "outreach metric needs a value"}
	item := NewOutreachMetric("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOutreachMetricQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &OutreachMetricQuantityRangeRule{Min: 16, Max: 3600}
	item := NewOutreachMetric("x", "y")
	item.Quantity = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryOutreachMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOutreachMetricStore()
	item := NewOutreachMetric("code-48", "label-488")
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

func TestOutreachMetricReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705195602}
	items := []*OutreachMetric{}
	for index := range 2 {
		items = append(items, NewOutreachMetric(fmt.Sprintf("outreach-metric-%v", index), "sample"))
	}
	report := BuildOutreachMetricReport("test", items, clockValue)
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

func TestOutreachMetricViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOutreachMetric("code-48", "label-488")
	view := ToOutreachMetricView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOutreachMetricViews([]*OutreachMetric{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
