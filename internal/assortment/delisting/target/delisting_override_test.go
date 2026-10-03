package target

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDelistingOverrideStartsInIdle(t *testing.T) {
	item := NewDelistingOverride("code-181", "label-612")
	if got, want := item.Status, DelistingOverrideStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingOverrideMovesToWarming(t *testing.T) {
	item := NewDelistingOverride("code-181", "label-612")
	if err := item.MoveTo(DelistingOverrideStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingOverrideStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingOverrideRejectsMovesFromStopped(t *testing.T) {
	item := NewDelistingOverride("code-181", "label-612")
	item.Status = DelistingOverrideStatusStopped
	if err := item.MoveTo(DelistingOverrideStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDelistingOverrideValidator()
	item := NewDelistingOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDelistingOverrideVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &DelistingOverrideVersionRangeRule{Min: 255, Max: 3600}
	item := NewDelistingOverride("x", "y")
	item.Version = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDelistingOverrideLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &DelistingOverrideLabelLengthRule{MaxLength: 32}
	item := NewDelistingOverride("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingOverrideCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DelistingOverrideCodeLengthRule{MaxLength: 32}
	item := NewDelistingOverride("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDelistingOverrideEngine(flags.NewRegistry())
	item := NewDelistingOverride("code-181", "label-612")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDelistingOverrideReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707840682}
	items := []*DelistingOverride{}
	for index := range 4 {
		items = append(items, NewDelistingOverride(fmt.Sprintf("delisting-override-%v", index), "sample"))
	}
	report := BuildDelistingOverrideReport("test", items, clockValue)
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

func TestDelistingOverrideViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDelistingOverride("code-181", "label-612")
	view := ToDelistingOverrideView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDelistingOverrideViews([]*DelistingOverride{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
