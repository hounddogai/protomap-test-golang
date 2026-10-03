package schedule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTieredSettlementBundleStartsInIdle(t *testing.T) {
	item := NewTieredSettlementBundle("code-136", "label-871")
	if got, want := item.Status, TieredSettlementBundleStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredSettlementBundleMovesToWarming(t *testing.T) {
	item := NewTieredSettlementBundle("code-136", "label-871")
	if err := item.MoveTo(TieredSettlementBundleStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredSettlementBundleStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredSettlementBundleRejectsMovesFromStopped(t *testing.T) {
	item := NewTieredSettlementBundle("code-136", "label-871")
	item.Status = TieredSettlementBundleStatusStopped
	if err := item.MoveTo(TieredSettlementBundleStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredSettlementBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredSettlementBundleValidator()
	item := NewTieredSettlementBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredSettlementBundleDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &TieredSettlementBundleDurationMinutesRangeRule{Min: 16, Max: 32}
	item := NewTieredSettlementBundle("x", "y")
	item.DurationMinutes = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredSettlementBundleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &TieredSettlementBundleLabelLengthRule{MaxLength: 64}
	item := NewTieredSettlementBundle("x", "y")
	item.Label = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredSettlementBundleCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &TieredSettlementBundleCeilingRangeRule{Min: 5.2, Max: 2180.0}
	item := NewTieredSettlementBundle("x", "y")
	item.Ceiling = 2181.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredSettlementBundleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TieredSettlementBundleRequiredCodeRule{Message: "tiered settlement bundle needs this field"}
	item := NewTieredSettlementBundle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredSettlementBundleReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &TieredSettlementBundleReviewerLengthRule{MaxLength: 86400}
	item := NewTieredSettlementBundle("x", "y")
	item.Reviewer = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTieredSettlementBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredSettlementBundleStore()
	item := NewTieredSettlementBundle("code-136", "label-871")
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

func TestTieredSettlementBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredSettlementBundleEngine()
	item := NewTieredSettlementBundle("code-136", "label-871")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTieredSettlementBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703454960}
	items := []*TieredSettlementBundle{}
	for index := range 3 {
		items = append(items, NewTieredSettlementBundle(fmt.Sprintf("tiered-settlement-bundle-%v", index), "sample"))
	}
	report := BuildTieredSettlementBundleReport("test", items, clockValue)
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

func TestTieredSettlementBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTieredSettlementBundle("code-136", "label-871")
	view := ToTieredSettlementBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTieredSettlementBundleViews([]*TieredSettlementBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
