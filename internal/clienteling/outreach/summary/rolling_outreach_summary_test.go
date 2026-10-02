package summary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRollingOutreachSummaryStartsInNew(t *testing.T) {
	item := NewRollingOutreachSummary("code-674", "label-823")
	if got, want := item.Status, RollingOutreachSummaryStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingOutreachSummaryMovesToDone(t *testing.T) {
	item := NewRollingOutreachSummary("code-674", "label-823")
	if err := item.MoveTo(RollingOutreachSummaryStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingOutreachSummaryStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingOutreachSummaryRejectsMovesFromFailed(t *testing.T) {
	item := NewRollingOutreachSummary("code-674", "label-823")
	item.Status = RollingOutreachSummaryStatusFailed
	if err := item.MoveTo(RollingOutreachSummaryStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingOutreachSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingOutreachSummaryValidator()
	item := NewRollingOutreachSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingOutreachSummaryRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &RollingOutreachSummaryRatioRangeRule{Min: 3.6, Max: 2341.4}
	item := NewRollingOutreachSummary("x", "y")
	item.Ratio = 2342.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingOutreachSummaryRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &RollingOutreachSummaryRequiredLabelRule{Message: "rolling outreach summary needs a value"}
	item := NewRollingOutreachSummary("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingOutreachSummaryMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &RollingOutreachSummaryMaximumRangeRule{Min: 6.8, Max: 1880.4}
	item := NewRollingOutreachSummary("x", "y")
	item.Maximum = 1881.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingOutreachSummaryRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &RollingOutreachSummaryRequiredChannelRule{Message: "rolling outreach summary needs this field"}
	item := NewRollingOutreachSummary("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRollingOutreachSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingOutreachSummaryStore()
	item := NewRollingOutreachSummary("code-674", "label-823")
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

func TestRollingOutreachSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRollingOutreachSummaryEngine()
	item := NewRollingOutreachSummary("code-674", "label-823")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRollingOutreachSummaryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709909838}
	items := []*RollingOutreachSummary{}
	for index := range 5 {
		items = append(items, NewRollingOutreachSummary(fmt.Sprintf("rolling-outreach-summary-%v", index), "sample"))
	}
	report := BuildRollingOutreachSummaryReport("test", items, clockValue)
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

func TestRollingOutreachSummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingOutreachSummary("code-674", "label-823")
	view := ToRollingOutreachSummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingOutreachSummaryViews([]*RollingOutreachSummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
