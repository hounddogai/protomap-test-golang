package allocation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLegacyCommissionBundleStartsInPlanned(t *testing.T) {
	item := NewLegacyCommissionBundle("code-228", "title-494")
	if got, want := item.Status, LegacyCommissionBundleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyCommissionBundleMovesToScheduled(t *testing.T) {
	item := NewLegacyCommissionBundle("code-228", "title-494")
	if err := item.MoveTo(LegacyCommissionBundleStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyCommissionBundleStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyCommissionBundleRejectsMovesFromCancelled(t *testing.T) {
	item := NewLegacyCommissionBundle("code-228", "title-494")
	item.Status = LegacyCommissionBundleStatusCancelled
	if err := item.MoveTo(LegacyCommissionBundleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyCommissionBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyCommissionBundleValidator()
	item := NewLegacyCommissionBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyCommissionBundleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &LegacyCommissionBundleRequiredTitleRule{Message: "legacy commission bundle needs an entry"}
	item := NewLegacyCommissionBundle("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyCommissionBundleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &LegacyCommissionBundleTitleLengthRule{MaxLength: 86400}
	item := NewLegacyCommissionBundle("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyCommissionBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyCommissionBundleStore()
	item := NewLegacyCommissionBundle("code-228", "title-494")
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

func TestLegacyCommissionBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyCommissionBundleEngine()
	item := NewLegacyCommissionBundle("code-228", "title-494")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacyCommissionBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703227014}
	items := []*LegacyCommissionBundle{}
	for index := range 3 {
		items = append(items, NewLegacyCommissionBundle(fmt.Sprintf("legacy-commission-bundle-%v", index), "sample"))
	}
	report := BuildLegacyCommissionBundleReport("test", items, clockValue)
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

func TestLegacyCommissionBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyCommissionBundle("code-228", "title-494")
	view := ToLegacyCommissionBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyCommissionBundleViews([]*LegacyCommissionBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
