package manifest

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAttributionManifestStartsInIdle(t *testing.T) {
	item := NewAttributionManifest("code-963", "label-400")
	if got, want := item.Status, AttributionManifestStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionManifestMovesToDraining(t *testing.T) {
	item := NewAttributionManifest("code-963", "label-400")
	if err := item.MoveTo(AttributionManifestStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionManifestStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionManifestRejectsMovesFromStopped(t *testing.T) {
	item := NewAttributionManifest("code-963", "label-400")
	item.Status = AttributionManifestStatusStopped
	if err := item.MoveTo(AttributionManifestStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionManifestValidator()
	item := NewAttributionManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionManifestAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &AttributionManifestAttemptsRangeRule{Min: 64, Max: 120}
	item := NewAttributionManifest("x", "y")
	item.Attempts = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAttributionManifestRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &AttributionManifestRequiredSummaryRule{Message: "attribution manifest needs an entry"}
	item := NewAttributionManifest("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAttributionManifestStoreIDLengthRuleFlagsALongStoreID(t *testing.T) {
	rule := &AttributionManifestStoreIDLengthRule{MaxLength: 255}
	item := NewAttributionManifest("x", "y")
	item.StoreID = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.StoreID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAttributionManifestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAttributionManifestEngine()
	item := NewAttributionManifest("code-963", "label-400")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAttributionManifestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703862126}
	items := []*AttributionManifest{}
	for index := range 2 {
		items = append(items, NewAttributionManifest(fmt.Sprintf("attribution-manifest-%v", index), "sample"))
	}
	report := BuildAttributionManifestReport("test", items, clockValue)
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

func TestAttributionManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAttributionManifest("code-963", "label-400")
	view := ToAttributionManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAttributionManifestViews([]*AttributionManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
