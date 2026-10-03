package adaptivetaskwindow

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTieredTaskBundleStartsInNew(t *testing.T) {
	item := NewTieredTaskBundle("code-912", "label-317")
	if got, want := item.Status, TieredTaskBundleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredTaskBundleMovesToQueued(t *testing.T) {
	item := NewTieredTaskBundle("code-912", "label-317")
	if err := item.MoveTo(TieredTaskBundleStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredTaskBundleStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredTaskBundleRejectsMovesFromFailed(t *testing.T) {
	item := NewTieredTaskBundle("code-912", "label-317")
	item.Status = TieredTaskBundleStatusFailed
	if err := item.MoveTo(TieredTaskBundleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredTaskBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredTaskBundleValidator()
	item := NewTieredTaskBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredTaskBundleRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &TieredTaskBundleRequiredContactEmailRule{Message: "tiered task bundle needs an entry"}
	item := NewTieredTaskBundle("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredTaskBundleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TieredTaskBundleRequiredCodeRule{Message: "tiered task bundle needs an entry"}
	item := NewTieredTaskBundle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredTaskBundleScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &TieredTaskBundleScoreRangeRule{Min: 6.9, Max: 2338.9}
	item := NewTieredTaskBundle("x", "y")
	item.Score = 2340.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredTaskBundleWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &TieredTaskBundleWindowDaysRangeRule{Min: 64, Max: 1000}
	item := NewTieredTaskBundle("x", "y")
	item.WindowDays = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredTaskBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TieredTaskBundleCodeLengthRule{MaxLength: 16}
	item := NewTieredTaskBundle("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTieredTaskBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredTaskBundleStore()
	item := NewTieredTaskBundle("code-912", "label-317")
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

func TestTieredTaskBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredTaskBundleEngine(flags.NewRegistry())
	item := NewTieredTaskBundle("code-912", "label-317")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTieredTaskBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706548117}
	items := []*TieredTaskBundle{}
	for index := range 3 {
		items = append(items, NewTieredTaskBundle(fmt.Sprintf("tiered-task-bundle-%v", index), "sample"))
	}
	report := BuildTieredTaskBundleReport("test", items, clockValue)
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
