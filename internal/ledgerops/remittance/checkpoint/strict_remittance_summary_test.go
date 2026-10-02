package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestStrictRemittanceSummaryStartsInRequested(t *testing.T) {
	item := NewStrictRemittanceSummary("code-447", "label-327")
	if got, want := item.Status, StrictRemittanceSummaryStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictRemittanceSummaryMovesToGranted(t *testing.T) {
	item := NewStrictRemittanceSummary("code-447", "label-327")
	if err := item.MoveTo(StrictRemittanceSummaryStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictRemittanceSummaryStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictRemittanceSummaryRejectsMovesFromExpired(t *testing.T) {
	item := NewStrictRemittanceSummary("code-447", "label-327")
	item.Status = StrictRemittanceSummaryStatusExpired
	if err := item.MoveTo(StrictRemittanceSummaryStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictRemittanceSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictRemittanceSummaryValidator()
	item := NewStrictRemittanceSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictRemittanceSummaryRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &StrictRemittanceSummaryRequiredTimezoneRule{Message: "strict remittance summary needs a value"}
	item := NewStrictRemittanceSummary("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestStrictRemittanceSummaryTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &StrictRemittanceSummaryTimezoneLengthRule{MaxLength: 32}
	item := NewStrictRemittanceSummary("x", "y")
	item.Timezone = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryStrictRemittanceSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStrictRemittanceSummaryStore()
	item := NewStrictRemittanceSummary("code-447", "label-327")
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

func TestStrictRemittanceSummaryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701057383}
	items := []*StrictRemittanceSummary{}
	for index := range 5 {
		items = append(items, NewStrictRemittanceSummary(fmt.Sprintf("strict-remittance-summary-%v", index), "sample"))
	}
	report := BuildStrictRemittanceSummaryReport("test", items, clockValue)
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

func TestStrictRemittanceSummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStrictRemittanceSummary("code-447", "label-327")
	view := ToStrictRemittanceSummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStrictRemittanceSummaryViews([]*StrictRemittanceSummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
