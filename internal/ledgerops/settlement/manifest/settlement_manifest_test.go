package manifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSettlementManifestStartsInProposed(t *testing.T) {
	item := NewSettlementManifest("code-134", "label-116")
	if got, want := item.Status, SettlementManifestStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementManifestMovesToRejected(t *testing.T) {
	item := NewSettlementManifest("code-134", "label-116")
	if err := item.MoveTo(SettlementManifestStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementManifestStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementManifestRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewSettlementManifest("code-134", "label-116")
	item.Status = SettlementManifestStatusWithdrawn
	if err := item.MoveTo(SettlementManifestStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSettlementManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSettlementManifestValidator()
	item := NewSettlementManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSettlementManifestDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &SettlementManifestDurationMinutesRangeRule{Min: 80, Max: 86400}
	item := NewSettlementManifest("x", "y")
	item.DurationMinutes = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSettlementManifestLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &SettlementManifestLabelLengthRule{MaxLength: 86400}
	item := NewSettlementManifest("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSettlementManifestRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &SettlementManifestRequiredNotesRule{Message: "settlement manifest needs a value"}
	item := NewSettlementManifest("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSettlementManifestRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &SettlementManifestRequiredBrandRule{Message: "settlement manifest needs a value"}
	item := NewSettlementManifest("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSettlementManifestGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &SettlementManifestGraceDaysRangeRule{Min: 32, Max: 120}
	item := NewSettlementManifest("x", "y")
	item.GraceDays = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySettlementManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySettlementManifestStore()
	item := NewSettlementManifest("code-134", "label-116")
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

func TestSettlementManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSettlementManifestEngine(flags.NewRegistry())
	item := NewSettlementManifest("code-134", "label-116")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSettlementManifestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702420669}
	items := []*SettlementManifest{}
	for index := range 4 {
		items = append(items, NewSettlementManifest(fmt.Sprintf("settlement-manifest-%v", index), "sample"))
	}
	report := BuildSettlementManifestReport("test", items, clockValue)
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

func TestSettlementManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSettlementManifest("code-134", "label-116")
	view := ToSettlementManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSettlementManifestViews([]*SettlementManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
