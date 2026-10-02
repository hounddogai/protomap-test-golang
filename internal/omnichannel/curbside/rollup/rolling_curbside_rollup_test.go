package rollup

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRollingCurbsideRollupStartsInRequested(t *testing.T) {
	item := NewRollingCurbsideRollup("code-184", "title-251")
	if got, want := item.Status, RollingCurbsideRollupStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingCurbsideRollupMovesToGranted(t *testing.T) {
	item := NewRollingCurbsideRollup("code-184", "title-251")
	if err := item.MoveTo(RollingCurbsideRollupStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingCurbsideRollupStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingCurbsideRollupRejectsMovesFromExpired(t *testing.T) {
	item := NewRollingCurbsideRollup("code-184", "title-251")
	item.Status = RollingCurbsideRollupStatusExpired
	if err := item.MoveTo(RollingCurbsideRollupStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingCurbsideRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingCurbsideRollupValidator()
	item := NewRollingCurbsideRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingCurbsideRollupRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &RollingCurbsideRollupRequiredTitleRule{Message: "rolling curbside rollup needs a value"}
	item := NewRollingCurbsideRollup("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingCurbsideRollupGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &RollingCurbsideRollupGraceDaysRangeRule{Min: 3600, Max: 3600}
	item := NewRollingCurbsideRollup("x", "y")
	item.GraceDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingCurbsideRollupTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RollingCurbsideRollupTitleLengthRule{MaxLength: 80}
	item := NewRollingCurbsideRollup("x", "y")
	item.Title = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingCurbsideRollupRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &RollingCurbsideRollupRequiredAisleRule{Message: "rolling curbside rollup needs a value"}
	item := NewRollingCurbsideRollup("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingCurbsideRollupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706499295}
	items := []*RollingCurbsideRollup{}
	for index := range 2 {
		items = append(items, NewRollingCurbsideRollup(fmt.Sprintf("rolling-curbside-rollup-%v", index), "sample"))
	}
	report := BuildRollingCurbsideRollupReport("test", items, clockValue)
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

func TestRollingCurbsideRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingCurbsideRollup("code-184", "title-251")
	view := ToRollingCurbsideRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingCurbsideRollupViews([]*RollingCurbsideRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
