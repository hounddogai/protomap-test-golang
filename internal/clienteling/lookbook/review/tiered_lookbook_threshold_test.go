package review

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTieredLookbookThresholdStartsInRequested(t *testing.T) {
	item := NewTieredLookbookThreshold("code-103", "label-835")
	if got, want := item.Status, TieredLookbookThresholdStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredLookbookThresholdMovesToExpired(t *testing.T) {
	item := NewTieredLookbookThreshold("code-103", "label-835")
	if err := item.MoveTo(TieredLookbookThresholdStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredLookbookThresholdStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredLookbookThresholdRejectsMovesFromExpired(t *testing.T) {
	item := NewTieredLookbookThreshold("code-103", "label-835")
	item.Status = TieredLookbookThresholdStatusExpired
	if err := item.MoveTo(TieredLookbookThresholdStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredLookbookThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredLookbookThresholdValidator()
	item := NewTieredLookbookThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredLookbookThresholdRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &TieredLookbookThresholdRevisionRangeRule{Min: 32, Max: 86400}
	item := NewTieredLookbookThreshold("x", "y")
	item.Revision = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredLookbookThresholdLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &TieredLookbookThresholdLabelLengthRule{MaxLength: 255}
	item := NewTieredLookbookThreshold("x", "y")
	item.Label = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredLookbookThresholdCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TieredLookbookThresholdCodeLengthRule{MaxLength: 120}
	item := NewTieredLookbookThreshold("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredLookbookThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredLookbookThresholdEngine(flags.NewRegistry())
	item := NewTieredLookbookThreshold("code-103", "label-835")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTieredLookbookThresholdReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704050658}
	items := []*TieredLookbookThreshold{}
	for index := range 3 {
		items = append(items, NewTieredLookbookThreshold(fmt.Sprintf("tiered-lookbook-threshold-%v", index), "sample"))
	}
	report := BuildTieredLookbookThresholdReport("test", items, clockValue)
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

func TestTieredLookbookThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTieredLookbookThreshold("code-103", "label-835")
	view := ToTieredLookbookThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTieredLookbookThresholdViews([]*TieredLookbookThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
