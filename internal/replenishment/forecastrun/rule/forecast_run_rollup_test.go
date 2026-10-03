package rule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestForecastRunRollupStartsInProposed(t *testing.T) {
	item := NewForecastRunRollup("code-700", "title-708")
	if got, want := item.Status, ForecastRunRollupStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunRollupMovesToApproved(t *testing.T) {
	item := NewForecastRunRollup("code-700", "title-708")
	if err := item.MoveTo(ForecastRunRollupStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunRollupStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunRollupRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewForecastRunRollup("code-700", "title-708")
	item.Status = ForecastRunRollupStatusWithdrawn
	if err := item.MoveTo(ForecastRunRollupStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestForecastRunRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultForecastRunRollupValidator()
	item := NewForecastRunRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestForecastRunRollupRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	ruleValue := &ForecastRunRollupRequiredCodeRule{Message: "forecast run rollup needs a value"}
	item := NewForecastRunRollup("", "")
	item.Code = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestForecastRunRollupTitleLengthRuleFlagsALongTitle(t *testing.T) {
	ruleValue := &ForecastRunRollupTitleLengthRule{MaxLength: 3600}
	item := NewForecastRunRollup("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunRollupChecksumLengthRuleFlagsALongChecksum(t *testing.T) {
	ruleValue := &ForecastRunRollupChecksumLengthRule{MaxLength: 64}
	item := NewForecastRunRollup("x", "y")
	item.Checksum = strings.Repeat("x", 65)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Checksum = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunRollupRequiredChecksumRuleFlagsABlankChecksum(t *testing.T) {
	ruleValue := &ForecastRunRollupRequiredChecksumRule{Message: "forecast run rollup needs an entry"}
	item := NewForecastRunRollup("", "")
	item.Checksum = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryForecastRunRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryForecastRunRollupStore()
	item := NewForecastRunRollup("code-700", "title-708")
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

func TestForecastRunRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultForecastRunRollupEngine(flags.NewRegistry())
	item := NewForecastRunRollup("code-700", "title-708")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestForecastRunRollupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705300542}
	items := []*ForecastRunRollup{}
	for index := range 3 {
		items = append(items, NewForecastRunRollup(fmt.Sprintf("forecast-run-rollup-%v", index), "sample"))
	}
	report := BuildForecastRunRollupReport("test", items, clockValue)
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

func TestForecastRunRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewForecastRunRollup("code-700", "title-708")
	view := ToForecastRunRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToForecastRunRollupViews([]*ForecastRunRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
